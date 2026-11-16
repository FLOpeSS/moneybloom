//go:build live

package ofac

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"moneybloom/internal/httpx"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	idx, err := p.index(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("TOTAL SDN entries=%d\n", len(idx.entries))

	type kv struct {
		code  string
		total int
	}
	var list []kv
	for c, cs := range idx.byCountry {
		list = append(list, kv{c, cs.Total})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].total > list[j].total })
	fmt.Println("TOP10 countries by Total:")
	for i, e := range list {
		if i >= 10 {
			break
		}
		fmt.Printf("  %s %d\n", e.code, e.total)
	}

	for _, code := range []string{"IR", "RU"} {
		cs := idx.byCountry[code]
		if cs == nil {
			fmt.Printf("SUMMARY %s: none\n", code)
			continue
		}
		fmt.Printf("SUMMARY %s total=%d entities=%d individuals=%d vessels=%d aircraft=%d\n",
			code, cs.Total, cs.Entities, cs.Individuals, cs.Vessels, cs.Aircraft)
		top := cs.Programs
		if len(top) > 5 {
			top = top[:5]
		}
		for _, p := range top {
			fmt.Printf("  program %s=%d\n", p.Name, p.Count)
		}
	}

	hits, err := p.SearchSanctions(context.Background(), "rosneft", 3)
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range hits {
		fmt.Printf("SEARCH rosneft[%d] id=%d type=%s name=%s countries=%v\n", i, h.ID, h.Type, h.Name, h.Countries)
	}
}
