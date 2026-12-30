package service

import (
	"auction-system/auctionsvc/model"
	"testing"
	"time"
)

func TestAuctionTerms(t *testing.T) {
	p := CreateAuctionPayload{Title: "Print", BasePrice: 100, MinIncrement: 1, RoundDurationSeconds: 60, TotalItems: 1, ItemsPerRound: 1}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*CreateAuctionPayload){
		func(x *CreateAuctionPayload) { x.ItemsPerRound = 2 },
		func(x *CreateAuctionPayload) { x.MinIncrement = 0 },
		func(x *CreateAuctionPayload) { x.Title = " " },
		func(x *CreateAuctionPayload) { x.RoundDurationSeconds = -1 },
	} {
		a := p
		change(&a)
		if a.validate() == nil {
			t.Fatalf("accepted %+v", a)
		}
	}
}
func TestExtension(t *testing.T) {
	s := New(nil)
	end := time.Now().Add(2 * time.Second)
	r := model.RoundSummary{EndAt: &end}
	a := model.Auction{AntiSnipingWindowSeconds: 4, AntiSnipingExtendSeconds: 10}
	s.applySnipingExtension(&a, &r)
	s.applySnipingExtension(&a, &r)
	if r.ExtensionMs != 10000 || !r.EndAt.Equal(end.Add(10*time.Second)) {
		t.Fatal(r)
	}
}
