package adapters

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/coreaiutils/mcptray/internal/execenv"
	"gopkg.in/yaml.v3"
)

// ExportMCPGW adds missing connections. Existing entries belong to the user,
// including their command, authentication adapter, arguments and timeouts.
func (c *OactlClient) ExportMCPGW(ctx context.Context) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	if c.Resolver.HomeDir == "" {
		return errors.New("missing home directory")
	}
	out, _, err := c.Runner.Run(ctx, execenv.ActionTimeout, bin, "export", "mcpgw", "--stdout", "--read-only", "--command", bin)
	if err != nil {
		return err
	}
	return addConnections(filepath.Join(c.Resolver.HomeDir, ".mcp_gateway", "gateway_manifest.yaml"), out)
}

func servers(raw []byte) (*yaml.Node, *yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if dec.Decode(&doc) != nil || dec.Decode(new(yaml.Node)) != io.EOF || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("expected one YAML manifest")
	}
	var check map[string]any
	if err := doc.Decode(&check); err != nil {
		return nil, nil, errors.New("invalid manifest mapping")
	}
	root := doc.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == "upstream_servers" {
			node := root.Content[i+1]
			if node.Kind != yaml.MappingNode {
				return nil, nil, errors.New("invalid upstream_servers")
			}
			return &doc, node, nil
		}
	}
	return nil, nil, errors.New("missing upstream_servers")
}

func addConnections(path string, generated []byte) error {
	_, src, err := servers(generated)
	if err != nil {
		return err
	}
	if len(src.Content) == 0 {
		return nil
	}
	original, err := os.ReadFile(path)
	fresh := errors.Is(err, os.ErrNotExist)
	if err != nil && !fresh {
		return err
	}
	if !fresh {
		doc, dst, err := servers(original)
		if err != nil {
			return err
		}
		existing := map[string]bool{}
		for i := 0; i < len(dst.Content); i += 2 {
			existing[dst.Content[i].Value] = true
		}
		before := len(dst.Content)
		for i := 0; i < len(src.Content); i += 2 {
			if !existing[src.Content[i].Value] {
				dst.Content = append(dst.Content, src.Content[i], src.Content[i+1])
			}
		}
		if len(dst.Content) == before {
			return nil
		}
		generated, err = yaml.Marshal(doc)
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".mcptray-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(generated)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if fresh {
		return os.Link(f.Name(), path)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular manifest file")
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, original) {
		return errors.New("manifest changed during export")
	}
	return os.Rename(f.Name(), path)
}
