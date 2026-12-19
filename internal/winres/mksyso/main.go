// Command mksyso writes a Windows resource object for an exe: icon, version
// details and manifest. Put the output in the main package's folder, named
// rsrc_windows_<arch>.syso, and `go build` links it in.
//
//	go run ./internal/winres/mksyso -ico assets/icon/spoolup.ico -version 3.0.0 \
//	    -name SpoolUp -file SpoolUp.exe -o cmd/spoolup/rsrc_windows_amd64.syso
package main

import (
	"flag"
	"fmt"
	"os"

	"spoolup/internal/winres"
)

func main() {
	ico := flag.String("ico", "", "the .ico file")
	out := flag.String("o", "rsrc_windows_amd64.syso", "output file")
	arch := flag.String("arch", "amd64", "amd64, 386 or arm64 (match the file name)")
	version := flag.String("version", "", "major.minor.patch[.build]; empty leaves out version details")
	name := flag.String("name", "SpoolUp", "product name")
	desc := flag.String("desc", "", "file description (default: the product name)")
	file := flag.String("file", "SpoolUp.exe", "original file name")
	manifest := flag.Bool("manifest", true, "include the default manifest (asInvoker, per-monitor DPI aware)")
	flag.Parse()

	o := winres.Options{Arch: *arch}
	if *ico != "" {
		b, err := os.ReadFile(*ico)
		if err != nil {
			fail(err)
		}
		o.ICO = b
	}
	if *version != "" {
		d := *desc
		if d == "" {
			d = *name
		}
		o.Version = &winres.Version{
			Version: *version, Product: *name, Description: d, Original: *file,
			Copyright: "SpoolUp contributors. Not affiliated with Cloud Imperium Games.",
		}
	}
	if *manifest {
		o.Manifest = winres.DefaultManifest
	}
	b, err := winres.Build(o)
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", *out, len(b))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mksyso:", err)
	os.Exit(1)
}
