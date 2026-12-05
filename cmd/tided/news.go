package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tided-io/tided/internal/envelope"
	"github.com/tided-io/tided/internal/news"
	"github.com/tided-io/tided/internal/store"
)

func fetchNews(m store.Module) (bool, error) {
	unlock, err := store.LockModule(m.Project, m.Name)
	if err != nil {
		return false, err
	}
	defer unlock()
	state := store.GetState(m.Project, m.Name)
	if state.NextAttempt.After(time.Now()) {
		return false, fmt.Errorf("news retry deferred until %s", state.NextAttempt.Format(time.RFC3339))
	}
	config := news.Config{}
	if m.News != nil {
		config = *m.News
	}
	prior, err := store.Files(m.Project, m.Name, news.MaxSnapshotBytes)
	var files []news.File
	if err == nil {
		for _, f := range prior {
			files = append(files, news.File{Path: f.Path, Content: f.Content, MIMEType: f.MIMEType})
		}
		files, err = news.Refresh(context.Background(), m.Source, config, envelope.Ceilings(m.Project).BytesPerFetch, files)
	}
	if err != nil {
		next := time.Now().Add(time.Minute)
		var fetchErr *news.FetchError
		if errors.As(err, &fetchErr) && fetchErr.RetryAt.After(next) {
			next = fetchErr.RetryAt
		}
		return false, errors.Join(err, store.RecordDeferredAttempt(m.Project, m.Name, err, next))
	}
	var stored []store.File
	for _, f := range files {
		stored = append(stored, store.File{Path: f.Path, Content: f.Content, MIMEType: f.MIMEType})
	}
	changed, err := store.PutFiles(m.Project, m.Name, stored)
	if err != nil {
		return false, errors.Join(err, store.RecordDeferredAttempt(m.Project, m.Name, err, time.Now().Add(time.Minute)))
	}
	return changed, store.PruneNews(m.Project, m.Name)
}
