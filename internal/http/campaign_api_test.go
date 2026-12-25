package http

import (
	"context"
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oxtoacart/bpool"

	torrons "github.com/krtffl/torro"
	"github.com/krtffl/torro/internal/domain"
)

type activeCampaignRepo struct {
	domain.CampaignRepo
	end string
}

func (r activeCampaignRepo) GetActive(context.Context) (*domain.Campaign, error) {
	return &domain.Campaign{EndDate: r.end}, nil
}

func TestCountdownWidgetDateIsCatalan(t *testing.T) {
	end := time.Date(time.Now().Year()+1, time.January, 6, 23, 59, 59, 0, time.UTC)
	tmpls, err := template.New("").Funcs(templateFuncs).ParseFS(torrons.Public, "public/templates/*.html")
	if err != nil {
		t.Fatalf("failed to parse templates: %v", err)
	}
	h := &Handler{
		template:     tmpls,
		bpool:        bpool.NewBufferPool(1),
		campaignRepo: activeCampaignRepo{end: end.Format(time.RFC3339)},
	}
	rec := httptest.NewRecorder()
	h.handleCountdownWidget(rec, httptest.NewRequest("GET", "/api/campaign/countdown/widget", nil))

	want := "Resultats finals: " + formatCatalanDate(end)
	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("countdown lacks %q:\n%s", want, rec.Body.String())
	}
}

func TestTorroPhoto(t *testing.T) {
	if len(torroPhoto("festuc.jpg")) == 0 {
		t.Error("embedded photo not found")
	}
	if torroPhoto("missing.jpg") != nil {
		t.Error("missing photo should be nil")
	}
}
