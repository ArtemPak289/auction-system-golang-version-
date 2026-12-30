package service

import (
	"context"
	"os"
	"testing"
	"time"

	"auction-system/auctionsvc/model"
	"auction-system/auctionsvc/store"
	"auction-system/shared"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Use separate throwaway databases so the scheduler never sees these auctions.
func TestSettlement(t *testing.T) {
	uri := os.Getenv("AUCTION_TEST_URI")
	if uri == "" {
		t.Skip("set AUCTION_TEST_URI to a test replica set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	suffix := primitive.NewObjectID().Hex()
	db := client.Database("auction_test_" + suffix)
	wallets := client.Database("users_test_" + suffix)
	defer db.Drop(ctx)
	defer wallets.Drop(ctx)
	st, err := store.New(ctx, uri, db.Name(), wallets.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close(ctx)
	svc := New(st)
	events := svc.Subscribe()
	defer svc.Unsubscribe(events)
	users := wallets.Collection("users")
	bidder := func() *shared.UserContext {
		id := primitive.NewObjectID()
		if _, err := users.InsertOne(ctx, bson.M{"_id": id, "balance": 1000, "locked": 0}); err != nil {
			t.Fatal(err)
		}
		return &shared.UserContext{ID: id.Hex(), Role: "bidder"}
	}
	first, second := bidder(), bidder()
	a, err := svc.CreateAuction(ctx, CreateAuctionPayload{Title: "Test", BasePrice: 50, MinIncrement: 10, RoundDurationSeconds: 3600, TotalItems: 1, ItemsPerRound: 1}, &shared.UserContext{Role: "admin"})
	if err != nil || a.ID.IsZero() {
		t.Fatal(a, err)
	}
	id := a.ID.Hex()
	a, err = svc.StartAuction(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	bid, err := svc.PlaceBid(ctx, id, first, 200, "")
	if err != nil || bid.ID.IsZero() {
		t.Fatal(bid, err)
	}
	if _, err := svc.PlaceBid(ctx, id, second, 300, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PlaceBid(ctx, id, first, 2000, bid.ID.Hex()); err == nil {
		t.Fatal("overdraft accepted")
	}
	if _, err := svc.PlaceBid(ctx, id, first, 400, bid.ID.Hex()); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute)
	a.Rounds[0].EndAt = &past
	if err := st.SaveAuction(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PlaceBid(ctx, id, second, 500, ""); err == nil {
		t.Fatal("late bid accepted")
	}
	for i := 0; i < 2; i++ {
		if err := svc.FinalizeRound(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.StartAuction(ctx, id); err == nil {
		t.Fatal("closed lot reopened")
	}
	// Failed bids and repeated settlement must not leak into the stream.
	want := []model.EventKind{model.EventAuctionCreated, model.EventAuctionStarted, model.EventBidPlaced, model.EventBidPlaced, model.EventBidPlaced, model.EventRoundClosed}
	history, err := svc.RecentEvents(ctx, id, 20)
	if err != nil || len(history) != len(want) {
		t.Fatalf("event history: %d events, err=%v", len(history), err)
	}
	for _, kind := range want {
		select {
		case ev := <-events:
			if ev.Kind != kind || ev.AuctionID != a.ID || ev.ID.IsZero() {
				t.Fatalf("expected %s, got %+v", kind, ev)
			}
			found := false
			for _, saved := range history {
				if saved.ID == ev.ID && saved.Kind == ev.Kind {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("event %v not in committed history", ev)
			}
		default:
			t.Fatalf("missing event %s", kind)
		}
	}
	if len(events) != 0 {
		t.Errorf("%d extra events", len(events))
	}
	for _, tc := range []struct {
		user    *shared.UserContext
		balance int
	}{{first, 600}, {second, 1000}} {
		err := users.FindOne(ctx, bson.M{"_id": mustObj(tc.user.ID), "balance": tc.balance, "locked": 0}).Err()
		if err != nil {
			t.Errorf("settlement for %s: %v", tc.user.ID, err)
		}
	}
}
