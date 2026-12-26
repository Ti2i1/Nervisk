package application

import (
	"encoding/json"
	"fmt"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"io"
	"os"
)

// Import validates one target without allowing inline secrets in files.
func (a *App) Import(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return fmt.Errorf("erwartet wird eine JSON-Datei mit maximal 8 KiB")
	}
	dec := json.NewDecoder(io.LimitReader(f, 8193))
	dec.DisallowUnknownFields()
	var t core.Target
	if dec.Decode(&t) != nil || dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("ungültige JSON-Zieldefinition")
	}
	id, err := a.Registry.Import(t)
	if err == nil {
		fmt.Println("SteadyNet ·", id)
	}
	return err
}
