//go:build live

package wikidata

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLive(t *testing.T) {
	ctx := context.Background()
	p := New(httpx.New())

	prof, err := p.CountryProfile(ctx, market.Country{Code: "BR", Name: "Brazil"})
	if err != nil {
		t.Fatalf("profile BR: %v", err)
	}
	fmt.Printf("BR name=%s official=%q\n", prof.Name, prof.OfficialName)
	fmt.Printf("BR head_of_state=%q head_of_government=%q\n", prof.HeadOfState, prof.HeadOfGovernment)
	fmt.Printf("BR government=%q\n", prof.Government)
	fmt.Printf("BR population=%d area=%.0f\n", prof.Population, prof.AreaKm2)
	fmt.Printf("BR borders=%d memberships=%v\n", len(prof.Borders), prof.Memberships)
	fmt.Printf("BR time_zones=%v languages=%v\n", prof.TimeZones, prof.Languages)
	fmt.Printf("BR legislature=%q ruling_parties=%v\n", prof.Legislature, prof.RulingParties)
	if prof.LastElection != nil {
		fmt.Printf("BR last_election=%s (%s) url=%s\n", prof.LastElection.Name, prof.LastElection.Date, prof.LastElection.URL)
	} else {
		fmt.Printf("BR last_election=(none)\n")
	}
	if prof.NextElection != nil {
		fmt.Printf("BR next_election=%s (%s) url=%s\n", prof.NextElection.Name, prof.NextElection.Date, prof.NextElection.URL)
	} else {
		fmt.Printf("BR next_election=(none)\n")
	}
}
