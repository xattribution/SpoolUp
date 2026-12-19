// Command sdbuild assembles SpoolUp's Stream Deck plugin:
//
//	go run ./streamdeck/tools/sdbuild [-out dist/streamdeck] [-version 3.0.0] [-exe spoolup-sd.exe] [-check]
//
// It builds bin/spoolup-sd.exe (or takes the one -exe names, such as a signed
// build), copies the manifest (with -version stamped in), property inspector
// and layouts from streamdeck/com.spoolup.deck.sdPlugin, the icons and catalog
// from data/, draws the manifest's PNG images with headless Edge, writes a
// SpoolUp profile per Stream Deck model from streamdeck/profiles.json,
// checks the result the way the Stream Deck app will read it, and zips it
// into SpoolUp.streamDeckPlugin. -check only checks a bundle already built.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"spoolup/internal/sdplugin"
	"spoolup/internal/sdplugin/render"
)

const pluginDir = "com.spoolup.deck.sdPlugin"

func main() {
	out := flag.String("out", filepath.Join("dist", "streamdeck"), "output folder")
	check := flag.Bool("check", false, "only check the bundle in -out")
	browser := flag.String("edge", "", "Edge or Chrome for the PNG images (default: find Edge)")
	version := flag.String("version", "", "the plugin's version, major.minor.patch (default: the source manifest's)")
	exe := flag.String("exe", "", "use this spoolup-sd.exe instead of building one (a signed build)")
	flag.Parse()
	if _, err := os.Stat("go.mod"); err != nil {
		fail(errors.New("run from the repository root"))
	}
	bundle := filepath.Join(*out, pluginDir)
	if !*check {
		if err := build(*out, bundle, *browser, *version, *exe); err != nil {
			fail(err)
		}
	}
	problems := validate(bundle)
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "  !", p)
	}
	if len(problems) > 0 {
		fail(fmt.Errorf("%d problems", len(problems)))
	}
	fmt.Println("checked:", bundle, "— no problems")
	if !*check {
		pkg := filepath.Join(*out, "SpoolUp.streamDeckPlugin")
		if err := zipDir(bundle, pkg); err != nil {
			fail(err)
		}
		exe, _ := os.Stat(filepath.Join(bundle, "bin", "spoolup-sd.exe"))
		zp, _ := os.Stat(pkg)
		fmt.Printf("exe %.2f MB, package %.2f MB: %s\n", float64(exe.Size())/1e6, float64(zp.Size())/1e6, pkg)
	}
}

// stampVersion sets the manifest's Version to a release's "3.0.0" as the
// four numbers the Stream Deck app wants ("3.0.0.0"), changing nothing else
// in the file. A pre-release suffix ("3.0.0-beta.1") is dropped.
func stampVersion(path, version string) error {
	nums := strings.Split(strings.SplitN(strings.SplitN(version, "-", 2)[0], "+", 2)[0], ".")
	for len(nums) < 4 {
		nums = append(nums, "0")
	}
	v := strings.Join(nums[:4], ".")
	if ok, _ := regexp.MatchString(`^\d+\.\d+\.\d+\.\d+$`, v); !ok {
		return fmt.Errorf("-version %q is not major.minor.patch", version)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(`("Version"\s*:\s*)"[^"]*"`)
	loc := re.FindSubmatchIndex(raw)
	if loc == nil {
		return errors.New("manifest.json has no Version")
	}
	out := append(append(append([]byte{}, raw[:loc[3]]...), []byte(`"`+v+`"`)...), raw[loc[1]:]...)
	return os.WriteFile(path, out, 0o644)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sdbuild:", err)
	os.Exit(1)
}

func build(out, bundle, browser, version, prebuilt string) error {
	if err := os.RemoveAll(bundle); err != nil {
		return err
	}
	src := filepath.Join("streamdeck", pluginDir)
	// the sources: manifest, property inspector, layouts
	if err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		return copyFile(p, filepath.Join(bundle, rel))
	}); err != nil {
		return err
	}
	for _, f := range []string{"icons.json", "actions.json", "stations.json", "i18n.json"} {
		if err := copyFile(filepath.Join("data", f), filepath.Join(bundle, "data", f)); err != nil {
			return err
		}
	}
	if version != "" {
		if err := stampVersion(filepath.Join(bundle, "manifest.json"), version); err != nil {
			return err
		}
	}
	if prebuilt != "" {
		fmt.Println("taking bin/spoolup-sd.exe from", prebuilt)
		if err := copyFile(prebuilt, filepath.Join(bundle, "bin", "spoolup-sd.exe")); err != nil {
			return err
		}
	} else {
		fmt.Println("building bin/spoolup-sd.exe")
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -H=windowsgui", "-o",
			filepath.Join(bundle, "bin", "spoolup-sd.exe"), "./cmd/spoolup-sd")
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("go build: %v\n%s", err, msg)
		}
	}

	var man manifest
	if err := readJSON(filepath.Join(bundle, "manifest.json"), &man); err != nil {
		return err
	}
	data := sdplugin.LoadData("data")
	fmt.Println("drawing the images")
	work, err := os.MkdirTemp("", "sdbuild-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := renderPictures(browser, bundle, work, pictures(data.Icons, art(data.Icons))); err != nil {
		return fmt.Errorf("images: %w", err)
	}

	fmt.Println("writing the profiles")
	names := map[string]string{}
	for _, a := range man.Actions {
		names[a.UUID] = a.Name
	}
	var stations []string
	for _, s := range data.Catalog.Stations {
		stations = append(stations, s.ID)
	}
	inCatalog := map[string]bool{}
	for _, a := range data.Catalog.Actions {
		inCatalog[a.ID] = true
	}
	profs, err := buildProfiles(filepath.Join("streamdeck", "profiles.json"), bundle, stations, inCatalog, names, man.Version)
	if err != nil {
		return err
	}
	for _, p := range profs {
		fmt.Printf("  %-17s type %-2d %2d pages, %3d keys and dials\n", p.name, p.typ, p.pages, p.keys)
	}
	return nil
}

// art is what each action looks like in the app's list and before the
// plugin draws it.
func art(icons render.Icons) []actionArt {
	key := func(f render.Face) string {
		if f.Ratio == 0 && f.Kind != render.KindQuantum {
			f.Ratio = render.NoRatio
		}
		return render.Render(icons, f)
	}
	plain := func(icon, label string) string {
		return key(render.Face{Kind: render.KindAction, Icon: icon, Label: label, Ratio: render.NoRatio})
	}
	return []actionArt{
		{"action", "gear", key(render.Face{Kind: render.KindAction, Icon: "gear", Label: "Gear", Look: render.On, Ratio: render.NoRatio})},
		{"gauge", "speed", key(render.Face{Kind: render.KindGauge, Caption: "Hull", Value: "100", Unit: "%", Ratio: 1000})},
		{"lamp", "lightbulb", key(render.Face{Kind: render.KindLamp, Value: "PWR", Level: render.Caution, Ratio: render.NoRatio})},
		{"alerts", "warning", key(render.Face{Kind: render.KindAlert, Label: "All clear", Ratio: render.NoRatio})},
		{"quantum", "quantum-jump", key(render.Face{Kind: render.KindQuantum, Value: "READY", Caption: "Quantum", Ratio: 1000, Look: render.On, Accent: render.Green})},
		{"shields", "shield", key(render.Face{Kind: render.KindShields, Value: "78", Label: "Shields", Shields: [4]int16{800, 700, 1000, 1000}, Ratio: render.NoRatio})},
		{"info", "location", key(render.Face{Kind: render.KindInfo, Caption: "Location", Text: "Area18", Ratio: render.NoRatio})},
		{"station", "stations", key(render.Face{Kind: render.KindAction, Icon: "pilot", Label: "Pilot", Look: render.On, Accent: render.Cyan, Ratio: render.NoRatio})},
		{"status", "link", key(render.Face{Kind: render.KindStatus, Value: "LIVE", Accent: render.Green, Text: "SpoolUp", Ratio: render.NoRatio})},
		{"instruments", "altitude", plain("altitude", "Instruments")},
		{"ship", "hull", plain("hull", "Ship")},
		{"power", "power", plain("power", "Power")},
		{"quantumdial", "quantum-jump", plain("quantum-jump", "Quantum")},
		{"opmode", "sliders", plain("sliders", "Op mode")},
	}
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// zipDir packs the bundle folder (with the folder itself at the root, as
// the Stream Deck app expects of a .streamDeckPlugin).
func zipDir(dir, dst string) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	base := filepath.Base(dir)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		name := filepath.ToSlash(filepath.Join(base, rel))
		if d.IsDir() {
			_, err := zw.Create(name + "/")
			return err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = w.Write(raw)
		return err
	})
	if err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(dst, buf.Bytes(), 0o644)
}

// ---------- checking ----------

type manifest struct {
	Name, Version, Author, UUID, Description, Icon, Category, CategoryIcon string
	CodePathWin, PropertyInspectorPath                                     string
	SDKVersion                                                             int
	Software                                                               struct{ MinimumVersion string }
	OS                                                                     []struct{ Platform, MinimumVersion string }
	Actions                                                                []struct {
		UUID, Name, Tooltip, Icon string
		Controllers               []string
		States                    []struct {
			Image     string
			ShowTitle bool
		}
		Encoder *struct {
			Layout string `json:"layout"`
			Icon   string
		}
	}
	Profiles []struct {
		Name                        string
		DeviceType                  int
		DontAutoSwitchWhenInstalled bool
	}
}

var reverseDNS = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9-]+)+$`)

func validate(bundle string) []string {
	var p []string
	bad := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }
	var m manifest
	if err := readJSON(filepath.Join(bundle, "manifest.json"), &m); err != nil {
		return []string{err.Error()}
	}
	if !reverseDNS.MatchString(m.UUID) {
		bad("plugin UUID %q is not lowercase reverse DNS", m.UUID)
	}
	if !strings.HasSuffix(filepath.Base(bundle), m.UUID+".sdPlugin") {
		bad("the folder must be named %s.sdPlugin", m.UUID)
	}
	if ok, _ := regexp.MatchString(`^\d+\.\d+\.\d+\.\d+$`, m.Version); !ok {
		bad("Version %q must be four numbers", m.Version)
	}
	if m.SDKVersion != 2 && m.SDKVersion != 3 {
		bad("SDKVersion %d", m.SDKVersion)
	}
	if m.Name == "" || m.Author == "" || m.Description == "" || m.Category == "" || m.Software.MinimumVersion == "" {
		bad("Name, Author, Description, Category and Software.MinimumVersion are required")
	}
	if len(m.OS) == 0 || m.OS[0].Platform != "windows" {
		bad("OS must list windows")
	}
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(bundle, filepath.FromSlash(rel)))
		return err == nil
	}
	if !exists(m.CodePathWin) {
		bad("CodePathWin %s is missing", m.CodePathWin)
	}
	if !exists(m.PropertyInspectorPath) {
		bad("PropertyInspectorPath %s is missing", m.PropertyInspectorPath)
	}
	image := func(what, rel string, w, h int) {
		for s, suffix := range map[int]string{1: "", 2: "@2x"} {
			path := filepath.Join(bundle, filepath.FromSlash(rel)+suffix+".png")
			f, err := os.Open(path)
			if err != nil {
				bad("%s: %s%s.png is missing", what, rel, suffix)
				continue
			}
			cfg, err := png.DecodeConfig(f)
			f.Close()
			if err != nil || cfg.Width != w*s || cfg.Height != h*s {
				bad("%s: %s%s.png is %dx%d, want %dx%d", what, rel, suffix, cfg.Width, cfg.Height, w*s, h*s)
			}
		}
	}
	image("Icon", m.Icon, 256, 256)
	image("CategoryIcon", m.CategoryIcon, 28, 28)
	seen := map[string]bool{}
	for _, a := range m.Actions {
		if !reverseDNS.MatchString(a.UUID) || !strings.HasPrefix(a.UUID, m.UUID+".") {
			bad("action UUID %q must be lowercase and start with %s.", a.UUID, m.UUID)
		}
		if seen[a.UUID] {
			bad("action %s listed twice", a.UUID)
		}
		seen[a.UUID] = true
		if a.Name == "" || a.Tooltip == "" || len(a.States) != 1 || len(a.Controllers) != 1 {
			bad("%s: Name, Tooltip, one State and one Controller", a.UUID)
		}
		image(a.UUID+" Icon", a.Icon, 20, 20)
		for _, s := range a.States {
			image(a.UUID+" State", s.Image, 72, 72)
		}
		isDial := len(a.Controllers) == 1 && a.Controllers[0] == "Encoder"
		if isDial != (a.Encoder != nil) {
			bad("%s: an Encoder action needs an Encoder block and only it", a.UUID)
		}
		if a.Encoder != nil {
			image(a.UUID+" Encoder.Icon", a.Encoder.Icon, 72, 72)
			p = append(p, checkLayout(bundle, a.Encoder.Layout)...)
		}
	}
	types := map[int]bool{}
	for _, pr := range m.Profiles {
		if types[pr.DeviceType] {
			bad("two profiles for DeviceType %d", pr.DeviceType)
		}
		types[pr.DeviceType] = true
		file := pr.Name + ".streamDeckProfile"
		if !exists(file) {
			bad("profile %s is missing", file)
			continue
		}
		p = append(p, checkProfile(filepath.Join(bundle, filepath.FromSlash(file)), seen)...)
		want := sdplugin.ProfileFor(pr.DeviceType)
		if want != pr.Name {
			bad("profile %s for type %d: the plugin switches to %q", pr.Name, pr.DeviceType, want)
		}
	}
	return p
}

func checkLayout(bundle, rel string) []string {
	var l struct {
		ID    string
		Items []struct {
			Key  string
			Type string
			Rect []int
		}
	}
	if err := readJSON(filepath.Join(bundle, filepath.FromSlash(rel)), &l); err != nil {
		return []string{err.Error()}
	}
	var p []string
	for _, it := range l.Items {
		if len(it.Rect) != 4 || it.Rect[0] < 0 || it.Rect[1] < 0 || it.Rect[0]+it.Rect[2] > 200 || it.Rect[1]+it.Rect[3] > 100 {
			p = append(p, fmt.Sprintf("layout %s: %s is outside 200x100", rel, it.Key))
		}
	}
	return p
}

func checkProfile(path string, actions map[string]bool) []string {
	var p []string
	bad := func(format string, a ...any) { p = append(p, filepath.Base(path)+": "+fmt.Sprintf(format, a...)) }
	zr, err := zip.OpenReader(path)
	if err != nil {
		return []string{err.Error()}
	}
	defer zr.Close()
	files := map[string][]byte{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		rc, _ := f.Open()
		files[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	var root string
	for name := range files {
		if strings.HasSuffix(name, ".sdProfile/manifest.json") && strings.Count(name, "/") == 1 {
			root = strings.TrimSuffix(name, "manifest.json")
		}
	}
	if root == "" {
		bad("no <UUID>.sdProfile/manifest.json")
		return p
	}
	var m struct {
		Device  struct{ Model string }
		Version string
		Pages   struct {
			Current, Default string
			Pages            []string
		}
	}
	_ = json.Unmarshal(files[root+"manifest.json"], &m)
	if m.Version != "2.0" || m.Device.Model == "" || len(m.Pages.Pages) == 0 || len(m.Pages.Pages) > 10 {
		bad("version %q, model %q, %d pages", m.Version, m.Device.Model, len(m.Pages.Pages))
	}
	for i, id := range append(append([]string{}, m.Pages.Pages...), m.Pages.Default) {
		raw, ok := files[root+"Profiles/"+pageDir(id)+"/manifest.json"]
		if !ok {
			bad("page %s has no folder", id)
			continue
		}
		var pg struct {
			Controllers []struct {
				Type    string
				Actions map[string]struct {
					UUID     string
					Settings map[string]any
				}
			}
		}
		if err := json.Unmarshal(raw, &pg); err != nil {
			bad("page %s: %v", id, err)
			continue
		}
		for _, c := range pg.Controllers {
			for pos, a := range c.Actions {
				if !actions[a.UUID] {
					bad("page %d %s: %s is not a manifest action", i, pos, a.UUID)
				}
				if pg, ok := a.Settings["page"].(float64); !ok || int(pg) != i {
					bad("page %d %s: settings.page is %v", i, pos, a.Settings["page"])
				}
			}
		}
	}
	return p
}
