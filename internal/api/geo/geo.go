package geo

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/france_depts.json data/circos_by_dept.json.gz data/communes_by_circo.json.gz
var dataFS embed.FS

// FranceDept represents a département contour path in SVG coordinates.
type FranceDept struct {
	Code  string    `json:"code"`
	Nom   string    `json:"nom"`
	D     string    `json:"d"`
	CX    float64   `json:"cx"`
	CY    float64   `json:"cy"`
	Inset []float64 `json:"inset,omitempty"`
}

// FranceMap holds the simplified SVG contours for France départements.
type FranceMap struct {
	ViewBox string       `json:"viewBox"`
	Depts   []FranceDept `json:"depts"`
}

// CircoShape represents a legislative constituency contour path in SVG coordinates.
type CircoShape struct {
	Numero string  `json:"numero"`
	Code   string  `json:"code"`
	Nom    string  `json:"nom"`
	D      string  `json:"d"`
	CX     float64 `json:"cx"`
	CY     float64 `json:"cy"`
}

// DeptCircos holds all constituency contours for a single département.
type DeptCircos struct {
	Code    string       `json:"code"`
	Nom     string       `json:"nom"`
	ViewBox string       `json:"viewBox"`
	Circos  []CircoShape `json:"circos"`
}

// CircoDetail is the combined payload for a département map + highlighted constituency + communes list.
type CircoDetail struct {
	DepartementCode string       `json:"departement_code"`
	DepartementNom  string       `json:"departement_nom,omitempty"`
	Numero          string       `json:"numero"`
	ViewBox         string       `json:"viewBox,omitempty"`
	Circonscriptions []CircoShape `json:"circonscriptions"`
	Communes        []string     `json:"communes"`
}

var (
	loadOnce     sync.Once
	loadErr      error
	franceMap    FranceMap
	circosByDept map[string]DeptCircos
	communesMap  map[string][]string
)

func readGzipJSON(path string, dst any) error {
	raw, err := dataFS.ReadFile(path)
	if err != nil {
		return err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer zr.Close()
	body, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dst)
}

func ensureLoaded() error {
	loadOnce.Do(func() {
		rawFrance, err := dataFS.ReadFile("data/france_depts.json")
		if err != nil {
			loadErr = fmt.Errorf("read france_depts.json: %w", err)
			return
		}
		if err := json.Unmarshal(rawFrance, &franceMap); err != nil {
			loadErr = fmt.Errorf("decode france_depts.json: %w", err)
			return
		}
		if err := readGzipJSON("data/circos_by_dept.json.gz", &circosByDept); err != nil {
			loadErr = fmt.Errorf("decode circos_by_dept.json.gz: %w", err)
			return
		}
		if err := readGzipJSON("data/communes_by_circo.json.gz", &communesMap); err != nil {
			loadErr = fmt.Errorf("decode communes_by_circo.json.gz: %w", err)
			return
		}
	})
	return loadErr
}

// NormalizeDept normalizes a département code (e.g. "1" -> "01", "2a" -> "2A", "ZA" -> "971").
func NormalizeDept(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	switch c {
	case "ZA":
		return "971"
	case "ZB":
		return "972"
	case "ZC":
		return "973"
	case "ZD":
		return "974"
	case "ZS":
		return "975"
	case "ZM":
		return "976"
	case "ZX":
		return "977"
	case "ZW":
		return "986"
	case "ZP":
		return "987"
	case "ZN":
		return "988"
	}
	if len(c) == 1 && c[0] >= '0' && c[0] <= '9' {
		return "0" + c
	}
	return c
}

// NormalizeCirco normalizes a constituency number (e.g. "01" -> "1").
func NormalizeCirco(num string) string {
	s := strings.TrimSpace(num)
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return strconv.Itoa(n)
	}
	return s
}

// GetFranceMap returns the embedded simplified France départements map.
func GetFranceMap() (FranceMap, error) {
	if err := ensureLoaded(); err != nil {
		return FranceMap{}, err
	}
	return franceMap, nil
}

// GetCircoDetail returns the département constituency shapes and communes list for (dept, circo).
func GetCircoDetail(dept, circo string) (CircoDetail, bool, error) {
	if err := ensureLoaded(); err != nil {
		return CircoDetail{}, false, err
	}
	d := NormalizeDept(dept)
	c := NormalizeCirco(circo)

	dc, hasDept := circosByDept[d]
	communes, hasComm := communesMap[d+"-"+c]
	if !hasDept && !hasComm {
		return CircoDetail{}, false, nil
	}

	out := CircoDetail{
		DepartementCode:  d,
		DepartementNom:   dc.Nom,
		Numero:           c,
		ViewBox:          dc.ViewBox,
		Circonscriptions: dc.Circos,
		Communes:         communes,
	}
	if out.Circonscriptions == nil {
		out.Circonscriptions = []CircoShape{}
	}
	if out.Communes == nil {
		out.Communes = []string{}
	}
	return out, true, nil
}
