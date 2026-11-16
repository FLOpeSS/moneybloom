package market

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// world-110m.json is the same Natural Earth 1:110m country geometry the
// frontend map uses (public domain), trimmed to iso2/iso3/name.
//
//go:embed world-110m.json
var worldGeoJSON []byte

type polygon [][][2]float64 // rings; ring 0 is the outer boundary, the rest are holes

type countryShape struct {
	iso2  string
	box   BBox
	polys []polygon
}

var (
	shapesOnce sync.Once
	shapes     []countryShape
)

func loadShapes() {
	var fc struct {
		Features []struct {
			Properties struct {
				ISO2 string `json:"iso2"`
			} `json:"properties"`
			Geometry struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(worldGeoJSON, &fc); err != nil {
		return
	}
	for _, f := range fc.Features {
		if f.Properties.ISO2 == "" {
			continue
		}
		var polys []polygon
		switch f.Geometry.Type {
		case "Polygon":
			var p polygon
			if json.Unmarshal(f.Geometry.Coordinates, &p) == nil {
				polys = append(polys, p)
			}
		case "MultiPolygon":
			var mp []polygon
			if json.Unmarshal(f.Geometry.Coordinates, &mp) == nil {
				polys = mp
			}
		}
		if len(polys) == 0 {
			continue
		}
		box := BBox{MinLon: 180, MinLat: 90, MaxLon: -180, MaxLat: -90}
		for _, p := range polys {
			for _, pt := range p[0] {
				box.MinLon = min(box.MinLon, pt[0])
				box.MaxLon = max(box.MaxLon, pt[0])
				box.MinLat = min(box.MinLat, pt[1])
				box.MaxLat = max(box.MaxLat, pt[1])
			}
		}
		shapes = append(shapes, countryShape{iso2: f.Properties.ISO2, box: box, polys: polys})
	}
}

// CountryAt returns the ISO2 code of the country containing the point, or ""
// for the open ocean / territories without a code. Uses 1:110m borders, so
// points within a few km of a border or on small islands may miss.
func CountryAt(lat, lon float64) string {
	shapesOnce.Do(loadShapes)
	for _, s := range shapes {
		if lon < s.box.MinLon || lon > s.box.MaxLon || lat < s.box.MinLat || lat > s.box.MaxLat {
			continue
		}
		for _, p := range s.polys {
			if inRing(p[0], lon, lat) {
				inHole := false
				for _, hole := range p[1:] {
					if inRing(hole, lon, lat) {
						inHole = true
						break
					}
				}
				if !inHole {
					return s.iso2
				}
			}
		}
	}
	return ""
}

// inRing is the even–odd ray-casting test.
func inRing(ring [][2]float64, x, y float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}
