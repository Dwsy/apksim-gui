package apksim

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type NativeSkin struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Origin string `json:"origin"`
	Device string `json:"device"`
	Kind   string `json:"kind"`
}

func skinCommand(ctx context.Context, env EnvInfo, args ...string) ([]byte, error) {
	if env.ApksimPath == "" {
		return nil, missingApksimErr()
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, env.ApksimPath, append([]string{"skin"}, args...)...)
	cmd.Env = withTMPDIR(os.Environ())
	cmd.Env = append(cmd.Env, "APKSIM_HOME="+env.StateDir, "APKSIM_NO_TRAIN=1")
	output, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(e.Stderr)))
		}
		return nil, err
	}
	return output, nil
}

func ListNativeSkins(ctx context.Context, env EnvInfo) ([]NativeSkin, error) {
	b, err := skinCommand(ctx, env, "list", "--json")
	if err != nil {
		return nil, err
	}
	var list []NativeSkin
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	return list, nil
}

type SkinLayout struct {
	Name    string `json:"name"`
	OuterW  int    `json:"outerW"`
	OuterH  int    `json:"outerH"`
	Quarter int    `json:"quarter"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Radius  int    `json:"radius"`
}

var skinDescription = regexp.MustCompile(`^([A-Za-z0-9._-]+): frame ([0-9]+)x([0-9]+) px \(x[0-9.]+, ([0-9]+) deg\), screen at (-?[0-9]+),(-?[0-9]+) ([0-9]+)x([0-9]+), corners ([0-9]+)`)
var validSkinName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func ParseSkinLayout(reply string) (SkinLayout, error) {
	if reply == "off" || strings.HasPrefix(reply, "off;") {
		return SkinLayout{Name: "off"}, nil
	}
	m := skinDescription.FindStringSubmatch(reply)
	if len(m) != 10 {
		return SkinLayout{}, fmt.Errorf("unexpected skin geometry: %s", reply)
	}
	num := func(i int) int { n, _ := strconv.Atoi(m[i]); return n }
	l := SkinLayout{Name: m[1], OuterW: num(2), OuterH: num(3), Quarter: num(4) / 90, X: num(5), Y: num(6), W: num(7), H: num(8), Radius: num(9)}
	if l.OuterW <= 0 || l.OuterH <= 0 || l.OuterW > 32768 || l.OuterH > 32768 || l.W <= 0 || l.H <= 0 || l.X < 0 || l.Y < 0 || l.X+l.W > l.OuterW || l.Y+l.H > l.OuterH || l.Quarter > 3 {
		return SkinLayout{}, fmt.Errorf("invalid skin rectangle: %s", reply)
	}
	return l, nil
}

type skinShape struct {
	Frame      string `json:"frame"`
	FrameLand  string `json:"frame-land"`
	FrameLand2 string `json:"frameLand"`
	Mask       string `json:"mask"`
	Screen     struct {
		Width  int
		Height int
	} `json:"screen"`
}
type skinManifest struct {
	Name string
	skinShape
	Cover *skinShape `json:"cover"`
}
type NativeSkinArchive struct {
	manifest skinManifest
	images   map[string][]byte
}

func ExportNativeSkin(ctx context.Context, env EnvInfo, name string) (*NativeSkinArchive, error) {
	if !validSkinName.MatchString(name) || name == "off" {
		return nil, fmt.Errorf("invalid skin name")
	}
	dir, err := os.MkdirTemp("/tmp", "apksim-skin-export-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	archivePath := filepath.Join(dir, "skin.zip")
	if _, err = skinCommand(ctx, env, "export", name, "--out", archivePath); err != nil {
		return nil, err
	}
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	read := func(file string, limit int64) ([]byte, error) {
		if file == "" || filepath.IsAbs(file) || strings.Contains(file, "..") || strings.Contains(file, "\\") {
			return nil, fmt.Errorf("invalid skin asset %q", file)
		}
		for _, f := range r.File {
			if f.Name != file {
				continue
			}
			if f.UncompressedSize64 > uint64(limit) {
				return nil, fmt.Errorf("skin asset too large: %s", file)
			}
			in, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer in.Close()
			b, err := io.ReadAll(io.LimitReader(in, limit+1))
			if int64(len(b)) > limit {
				return nil, fmt.Errorf("skin asset too large")
			}
			return b, err
		}
		return nil, fmt.Errorf("skin asset missing: %s", file)
	}
	data, err := read("skin.json", 1<<20)
	if err != nil {
		return nil, err
	}
	a := &NativeSkinArchive{images: map[string][]byte{}}
	if err = json.Unmarshal(data, &a.manifest); err != nil {
		return nil, err
	}
	if a.manifest.Name != name {
		return nil, fmt.Errorf("skin export returned %q instead of %q", a.manifest.Name, name)
	}
	shapes := []*skinShape{&a.manifest.skinShape}
	if a.manifest.Cover != nil {
		shapes = append(shapes, a.manifest.Cover)
	}
	for _, shape := range shapes {
		if shape.Frame == "" {
			shape.Frame = "frame.png"
		}
		if shape.FrameLand == "" {
			shape.FrameLand = shape.FrameLand2
		}
		for _, file := range []string{shape.Frame, shape.FrameLand, shape.Mask} {
			if file == "" {
				continue
			}
			if _, ok := a.images[file]; ok {
				continue
			}
			b, err := read(file, 32<<20)
			if err != nil {
				return nil, err
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 {
				return nil, fmt.Errorf("invalid PNG %s", file)
			}
			a.images[file] = b
		}
	}
	return a, nil
}

type SkinVisual struct {
	SkinLayout
	Frame        []byte `json:"frame"`
	Mask         []byte `json:"mask,omitempty"`
	FrameQuarter int    `json:"frameQuarter"`
	MaskQuarter  int    `json:"maskQuarter"`
}

func (a *NativeSkinArchive) Visual(l SkinLayout) (SkinVisual, error) {
	if l.Name != a.manifest.Name {
		return SkinVisual{}, fmt.Errorf("skin name mismatch")
	}
	part := &a.manifest.skinShape
	ratio := func(w, h int) float64 {
		if w <= 0 || h <= 0 {
			return math.Inf(1)
		}
		return float64(max(w, h)) / float64(min(w, h))
	}
	score := func(p *skinShape) float64 {
		return math.Abs(ratio(p.Screen.Width, p.Screen.Height)/ratio(l.W, l.H) - 1)
	}
	if a.manifest.Cover != nil && score(a.manifest.Cover) < score(part) {
		part = a.manifest.Cover
	}
	if score(part) > .011 {
		return SkinVisual{}, fmt.Errorf("active device does not match the exported skin")
	}
	name, turns := part.Frame, l.Quarter
	if part == &a.manifest.skinShape && part.FrameLand != "" && l.Quarter%2 == 1 {
		name = part.FrameLand
		turns = 0
		if l.Quarter == 3 {
			turns = 2
		}
	}
	frame := a.images[name]
	if len(frame) == 0 {
		return SkinVisual{}, fmt.Errorf("missing frame pixels")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(frame))
	if err != nil {
		return SkinVisual{}, err
	}
	w, h := cfg.Width, cfg.Height
	if turns%2 == 1 {
		w, h = h, w
	}
	if math.Abs((float64(w)/float64(h))/(float64(l.OuterW)/float64(l.OuterH))-1) > .02 {
		return SkinVisual{}, fmt.Errorf("frame layout does not match engine geometry")
	}
	return SkinVisual{SkinLayout: l, Frame: frame, Mask: a.images[part.Mask], FrameQuarter: turns, MaskQuarter: l.Quarter}, nil
}
