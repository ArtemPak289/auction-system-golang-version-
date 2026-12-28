package store

import (
	"context"
	"errors"
	"time"

	"auction-system/auctionsvc/model"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Store struct {
	client   *mongo.Client
	users    *mongo.Collection
	auctions *mongo.Collection
	bids     *mongo.Collection
	events   *mongo.Collection
}

func New(ctx context.Context, uri, db, usersDB string) (*Store, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	d := client.Database(db)
	return &Store{
		client: client, users: client.Database(usersDB).Collection("users"),
		auctions: d.Collection("auctions"),
		bids:     d.Collection("bids"),
		events:   d.Collection("events"),
	}, nil
}

func (s *Store) Close(ctx context.Context) error {
	return s.client.Disconnect(ctx)
}

func (s *Store) CreateAuction(ctx context.Context, a *model.Auction) error {
	now := time.Now()
	a.ID = primitive.NewObjectID()
	a.CreatedAt = now
	a.UpdatedAt = now
	if a.Status == "" {
		a.Status = model.StatusScheduled
	}
	_, err := s.auctions.InsertOne(ctx, a)
	return err
}

func (s *Store) ListAuctions(ctx context.Context) ([]model.Auction, error) {
	cur, err := s.auctions.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	res := []model.Auction{}
	if err := cur.All(ctx, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Store) GetAuction(ctx context.Context, id string) (*model.Auction, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	var a model.Auction
	err = s.auctions.FindOne(ctx, bson.M{"_id": oid}).Decode(&a)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) SaveAuction(ctx context.Context, a *model.Auction) error {
	a.UpdatedAt = time.Now()
	_, err := s.auctions.ReplaceOne(ctx, bson.M{"_id": a.ID}, a)
	return err
}

func (s *Store) InsertBid(ctx context.Context, b *model.Bid) error {
	now := time.Now()
	b.ID = primitive.NewObjectID()
	b.CreatedAt = now
	b.UpdatedAt = now
	_, err := s.bids.InsertOne(ctx, b)
	return err
}

func (s *Store) UpdateBid(ctx context.Context, b *model.Bid) error {
	b.UpdatedAt = time.Now()
	_, err := s.bids.ReplaceOne(ctx, bson.M{"_id": b.ID}, b)
	return err
}

func (s *Store) FindBid(ctx context.Context, id string) (*model.Bid, error) {
	oid, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	var b model.Bid
	err = s.bids.FindOne(ctx, bson.M{"_id": oid}).Decode(&b)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) ActiveBids(ctx context.Context, auctionID primitive.ObjectID) ([]model.Bid, error) {
	cur, err := s.bids.Find(ctx, bson.M{"auctionId": auctionID, "status": model.BidActive}, options.Find().SetSort(bson.D{{Key: "amount", Value: -1}, {Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var res []model.Bid
	if err := cur.All(ctx, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Store) AppendEvent(ctx context.Context, ev *model.Event) error {
	ev.CreatedAt = time.Now()
	_, err := s.events.InsertOne(ctx, ev)
	return err
}

func (s *Store) RecentEvents(ctx context.Context, auctionID string, limit int64) ([]model.Event, error) {
	filter := bson.M{}
	if auctionID != "" {
		oid, err := primitive.ObjectIDFromHex(auctionID)
		if err != nil {
			return nil, err
		}
		filter["auctionId"] = oid
	}
	cur, err := s.events.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var res []model.Event
	if err := cur.All(ctx, &res); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Store) WithTransaction(ctx context.Context, fn func(sessCtx mongo.SessionContext) error) error {
	sess, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		return nil, fn(sc)
	})
	return err
}

// Move funds in the same replica-set transaction as the auction and bid.
// HTTP calls cannot be rolled back, and Mongo may retry the callback.
func (s *Store) Wallet(ctx context.Context, user primitive.ObjectID, balance, locked int64) error {
	filter := bson.M{"_id": user}
	if balance < 0 {
		filter["balance"] = bson.M{"$gte": -balance}
	}
	if locked < 0 {
		filter["locked"] = bson.M{"$gte": -locked}
	}
	result, err := s.users.UpdateOne(ctx, filter, bson.M{"$inc": bson.M{"balance": balance, "locked": locked}, "$set": bson.M{"updatedAt": time.Now()}})
	if err != nil {
		return err
	}
	if result.MatchedCount != 1 {
		return errors.New("insufficient funds")
	}
	return nil
}

// Only load IDs that actually need work. Full rounds are re-read in the transaction.
func (s *Store) Due(ctx context.Context, now time.Time) ([]model.Auction, error) {
	filter := bson.M{"$or": bson.A{
		bson.M{"status": model.StatusScheduled, "startAt": bson.M{"$lte": now}},
		bson.M{"status": model.StatusRunning, "rounds": bson.M{"$elemMatch": bson.M{"status": "running", "endAt": bson.M{"$lte": now}}}},
	}}
	cur, err := s.auctions.Find(ctx, filter, options.Find().SetProjection(bson.M{"status": 1, "startAt": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var res []model.Auction
	err = cur.All(ctx, &res)
	return res, err
}
