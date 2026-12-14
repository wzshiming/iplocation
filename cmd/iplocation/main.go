package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/inject"
	"github.com/wzshiming/iplocation/server"
	"github.com/wzshiming/iplocation/source"
)

var (
	addr        string
	trustProxy  bool
	cacheDir    string
	querySource string = "sapics-geolite2-city"
)

var (
	cmdRoot = cobra.Command{
		Use:           "iplocation",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmdServer = cobra.Command{
		Use:   "server",
		Short: "Run iplocation server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServer(cmd.Context())
		},
	}
	cmdQuery = cobra.Command{
		Use:   "query [ip]",
		Short: "Run iplocation query",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			src, err := newSource(querySource)
			if err != nil {
				return err
			}
			addr, err := netip.ParseAddr(args[0])
			if err != nil {
				return err
			}
			data, err := src.Lookup(addr)
			if err != nil {
				data = map[string]any{
					"error": err.Error(),
				}
			}
			encoder := json.NewEncoder(os.Stdout)
			encoder.SetIndent("", "  ")
			return encoder.Encode(data)
		},
	}
	injectServer = cobra.Command{
		Use:   "inject",
		Short: "Inject IP location",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			src, err := newSource(querySource)
			if err != nil {
				return err
			}
			_, err = io.Copy(os.Stdout, inject.NewReader(os.Stdin, func(addr netip.Addr) ([]byte, bool) {
				data, err := src.Lookup(addr)
				if err != nil {
					return []byte(fmt.Sprintf("<>%s", addr)), true
				}
				return []byte(fmt.Sprintf("<%s>%s", data, addr)), true
			}))
			return err
		},
	}
	cmdList = cobra.Command{
		Use:   "list",
		Short: "Run iplocation list source",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			encoder := json.NewEncoder(os.Stdout)
			encoder.SetIndent("", "  ")
			return encoder.Encode(allSourceList)
		},
	}
)

var allSourceList = allSource()

func allSource() []string {
	keys := make([]string, 0, len(source.Sources))
	for k := range source.Sources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// newSource returns the named source, using the cache directory given by
// --cache-dir if any.
func newSource(name string) (source.Source, error) {
	if cacheDir == "" {
		src, ok := source.Sources[name]
		if !ok {
			return nil, fmt.Errorf("%w: %s", source.ErrUnknownSource, name)
		}
		return src, nil
	}
	return source.New(name, iplocation.WithCachePath(cacheDir))
}

// allSources returns every source, using the cache directory given by
// --cache-dir if any.
func allSources() (map[string]source.Source, error) {
	sources := make(map[string]source.Source, len(source.Sources))
	for name := range source.Sources {
		src, err := newSource(name)
		if err != nil {
			return nil, err
		}
		sources[name] = src
	}
	return sources, nil
}

func runServer(ctx context.Context) error {
	sources, err := allSources()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           server.NewServer(sources, server.WithTrustProxy(trustProxy)).ServeMux(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// The first lookup of a source waits for its download.
		WriteTimeout: 30 * time.Minute,
		IdleTimeout:  2 * time.Minute,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	fmt.Fprintln(os.Stderr, "shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	if errors.Is(err, context.DeadlineExceeded) {
		err = srv.Close()
	}
	return err
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmdServer.Flags().StringVar(&addr, "addr", ":8080", "http service address")
	cmdServer.Flags().BoolVar(&trustProxy, "trust-proxy", false, "use X-Forwarded-For / X-Real-IP for /api/ip/me (only behind a reverse proxy)")
	cmdRoot.PersistentFlags().StringVar(&cacheDir, "cache-dir", "", "directory to cache databases in (default ~/.iplocation)")
	cmdRoot.AddCommand(&cmdServer)
	cmdRoot.AddCommand(&cmdQuery)
	cmdRoot.AddCommand(&cmdList)
	cmdRoot.AddCommand(&injectServer)
	cmdRoot.PersistentFlags().StringVar(&querySource, "source", querySource, "one of ("+strings.Join(allSourceList, ", ")+")")
	err := cmdRoot.ExecuteContext(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
