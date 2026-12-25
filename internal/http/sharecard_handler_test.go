package http

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"

	"github.com/krtffl/torro/internal/domain"
)

type oneVoteUserRepo struct{ domain.UserRepo }

func (oneVoteUserRepo) Get(context.Context, string) (*domain.User, error) {
	return &domain.User{VoteCount: 1}, nil
}

type topTorroEloRepo struct {
	domain.UserEloSnapshotRepo
	image string
}

func (r topTorroEloRepo) GetUserGlobalLeaderboard(context.Context, string, domain.TorroFilter) ([]*domain.UserLeaderboardEntry, error) {
	return []*domain.UserLeaderboardEntry{{TorronName: "Festuc", TorronImage: r.image, Rank: 1}}, nil
}

// TestShareCardUsesTheTopTorroPhoto guards the handler's side of the photo:
// dropping it would silently leave the card without one.
func TestShareCardUsesTheTopTorroPhoto(t *testing.T) {
	card := func(image string) []byte {
		h := &Handler{userRepo: oneVoteUserRepo{}, userEloRepo: topTorroEloRepo{image: image}}
		req := httptest.NewRequest("GET", "/share/card.png", nil)
		req = req.WithContext(context.WithValue(req.Context(), userIDKey, "u1"))
		rec := httptest.NewRecorder()
		h.shareCard(rec, req)
		if rec.Code != 200 {
			t.Fatalf("shareCard(%q) = %d", image, rec.Code)
		}
		return rec.Body.Bytes()
	}
	if bytes.Equal(card("festuc.jpg"), card("generic.svg")) {
		t.Error("the card is the same with and without a product photo")
	}
}
