// Package overture reads Overture Maps' places in Romania: the pins of businesses' own
// Facebook and Bing listings, which the geocoder's "overture" rule places a company at
// (../geocode/placement_rules/overture.go).
//
// places.sql, run by `make overture`, writes them to a CSV.
package overture

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

type Place struct {
	Name, Address string
	Point         geo.Point
	Street        address.Street // of Address
}

// Places are the places by the key of their name (see nameKey).
type Places map[string][]*Place

// maxPlacesPerName drops the names of chains: a company's seat can't be told among its shops.
const maxPlacesPerName = 3

// Load reads the places; none when the file is missing.
func Load(path string) (Places, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Printf("    Overture's places are left out: `make overture` downloads them to %s\n", path)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := csv.NewReader(bufio.NewReader(file))
	if _, err := reader.Read(); err != nil { // header: name,address,lat,lon
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	places := Places{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		lat, latErr := strconv.ParseFloat(record[2], 64)
		lon, lonErr := strconv.ParseFloat(record[3], 64)
		if latErr != nil || lonErr != nil {
			continue
		}
		place := &Place{Name: record[0], Address: record[1], Point: geo.Point{Lat: lat, Lon: lon},
			Street: address.ParseStreet(streetOf(record[1]))}
		for _, key := range placeKeys(record[0]) {
			places[key] = append(places[key], place)
		}
	}
	for key, named := range places {
		if len(named) > maxPlacesPerName {
			delete(places, key)
		}
	}
	fmt.Printf("    %d Overture place names\n", len(places))
	return places, nil
}

// Named returns the places named like a company.
func (places Places) Named(companyName string) []*Place {
	return places[nameKey(companyName)]
}

var legalForms = map[string]bool{"srl": true, "sa": true, "snc": true, "scs": true, "sca": true, "sc": true,
	"pfa": true, "pf": true, "ii": true, "if": true, "ra": true}

// nameKey is a name without its legal form, folded (address.Fold) so that
// "MARMUR FIT S.R.L." and "MarmurFit" match; "" when too short to tell companies apart.
func nameKey(name string) string {
	words := strings.Fields(address.Clean(strings.ReplaceAll(name, ".", "")))
	var kept []string
	for i, word := range words {
		if !legalForms[word] && !(word == "d" && i > 0 && words[i-1] == "srl") { // SRL-D
			kept = append(kept, word)
		}
	}
	key := address.Fold(strings.Join(kept, " "))
	if len(key) < 4 {
		return ""
	}
	return key
}

// nameParts splits a listing's name from what it adds: "Iron Remat - Fier vechi", "Ana (Cluj)".
var nameParts = regexp.MustCompile(`\s[-–|]\s|[,(|]`)

// placeKeys are the keys of a place's whole name and of each of its parts.
func placeKeys(name string) []string {
	keys := []string{nameKey(name)}
	for _, part := range nameParts.Split(name, -1) {
		keys = append(keys, nameKey(part))
	}
	slices.Sort(keys)
	return slices.DeleteFunc(slices.Compact(keys), func(key string) bool { return key == "" })
}

var trailingNumber = regexp.MustCompile(`(?i)[\s,]+(?:nr\.?\s*)?\d+\s*[a-z]?(?:[/-]\d*[a-z]?)?$`)

// streetOf takes the street out of a one-line address: the part that starts with a street
// type, else the first, without its house number ("Bloc C1, Nr 19, Strada Luminii 19" ->
// "Strada Luminii").
func streetOf(line string) string {
	parts := strings.Split(line, ",")
	street := parts[0]
	for _, part := range parts {
		if address.HasStreetType(part) {
			street = part
			break
		}
	}
	return trailingNumber.ReplaceAllString(strings.TrimSpace(street), "")
}
