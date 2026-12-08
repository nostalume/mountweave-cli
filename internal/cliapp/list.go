package cliapp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	core "github.com/nostalume/mountweave"
)

func (app *App) list(ctx context.Context, c *core.Core, a arguments, query core.Query, trashView bool, out, diagnostics io.Writer, project fileErrorProjection, release func(string) error) int {
	out, finish, err := prepareStream(ctx, out, true)
	if err != nil {
		return app.listOutputFailed(diagnostics, release(""))
	}
	defer finish(nil)

	buffer := bufio.NewWriter(out)
	encoder := json.NewEncoder(buffer)
	if a.json {
		buffer.WriteString(`{"result":{"items":[`)
	}
	pageSize := core.DefaultPage
	if a.limit > 0 {
		pageSize = min(a.limit, pageSize)
	}

	req := core.ListRequest{Query: query, Limit: pageSize, CursorTTL: time.Minute}
	state, count := "complete", 0
	var outputErr error
	for {
		page, pageErr := c.List(ctx, LocalActor, req)
		if pageErr != nil {
			err = project(pageErr, "", "")
			break
		}
		more := page.NextCursor != nil
		if more {
			req.Cursor = *page.NextCursor
		}
		items := page.Items
		if a.limit > 0 && len(items) >= a.limit-count {
			remaining := a.limit - count
			if len(items) > remaining || more {
				state = "limited"
			}
			items = items[:remaining]
		}
		for _, entry := range items {
			if a.json {
				if count > 0 {
					buffer.WriteByte(',')
				}
				if trashView && entry.Virtual {
					path := trashVolume + entry.Address.Value()
					entry.Address = core.Address{}
					outputErr = encoder.Encode(struct {
						core.Entry
						Path string `json:"path"`
					}{entry, path})
				} else {
					outputErr = encoder.Encode(entry)
				}
			} else {
				name := entry.Name
				if query.Delimiter() != "" && query.Address().IsPrefix() {
					name = strings.TrimPrefix(name, query.Address().Value())
				}
				buffer.WriteString(displayText(name))
				if trashView && !entry.Virtual {
					if entry.Kind == core.Directory {
						buffer.WriteString(" [folder]")
					}
					info := entry.Recycle
					if info != nil && info.DeletedAt != nil {
						buffer.WriteString("\tdeleted ")
						buffer.WriteString(info.DeletedAt.UTC().Format(time.RFC3339))
					}
					buffer.WriteString("\toriginal ")
					if info != nil && info.OriginalPath != "" {
						buffer.WriteString(displayText(info.OriginalPath))
					} else {
						buffer.WriteString("unknown")
					}
				} else if entry.Kind == core.Directory {
					buffer.WriteByte('/')
				}
				outputErr = buffer.WriteByte('\n')
			}
			if outputErr != nil {
				break
			}
			count++
		}
		if outputErr == nil {
			outputErr = buffer.Flush()
		}
		if outputErr != nil || !more || state == "limited" {
			break
		}
	}
	retirement := release(req.Cursor)
	if outputErr != nil {
		return app.listOutputFailed(diagnostics, retirement)
	}
	err = errors.Join(err, retirement)
	p := AppProblem(app, err)
	if a.json {
		if err != nil {
			state = "failed"
		}
		body, encodeErr := json.Marshal(p)
		_, writeErr := fmt.Fprintf(buffer, `],"state":%q},"error":%s}`+"\n", state, body)
		if encodeErr != nil || writeErr != nil || buffer.Flush() != nil {
			return app.listOutputFailed(diagnostics, retirement)
		}
	} else if p != nil {
		printProblem(diagnostics, p)
	}
	return status(p)
}

func (app *App) listOutputFailed(diagnostics io.Writer, retirement error) int {
	outputFailure(diagnostics)
	if retirement != nil {
		fmt.Fprintf(diagnostics, "shutdown_failed: Mount retirement. %s\n", AppProblem(app, retirement).Message)
	}
	return 1
}

func releaseListCursor(ctx context.Context, c *core.Core, cursor string) error {
	if cursor == "" {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := c.ReleaseCursor(cleanup, LocalActor, cursor); core.CodeOf(err) != core.CursorUnavailable {
		return err
	}
	return nil
}
