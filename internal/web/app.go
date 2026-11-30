package web

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"docsearch/internal/index"
	"docsearch/internal/mockllm"
	"docsearch/internal/search"
	"docsearch/internal/store"
)

// App wires storage, indexer, search engine and model client together.
type App struct {
	Store        *store.Store
	DefaultModel string

	buildMu sync.Mutex
	progMu  sync.RWMutex
	prog    store.Progress

	engine *search.Engine
}

func NewApp(st *store.Store, defaultModel string) *App {
	return &App{Store: st, DefaultModel: defaultModel, engine: search.New()}
}

// GetConfig returns config with model defaults applied.
func (a *App) GetConfig() (store.ConfigDoc, error) {
	cfg, err := a.Store.LoadConfig()
	if err != nil {
		return cfg, err
	}
	if cfg.Model == "" {
		cfg.Model = a.DefaultModel
	}
	return cfg, nil
}

// SetConfig validates and persists the document directory and model settings.
func (a *App) SetConfig(cfg store.ConfigDoc) (store.ConfigDoc, error) {
	dir := strings.TrimSpace(cfg.DocDir)
	if dir == "" {
		return cfg, errors.New("资料目录不能为空")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return cfg, errors.New("资料目录不存在或不可访问")
	}
	if !info.IsDir() {
		return cfg, errors.New("资料目录不是文件夹")
	}
	if cfg.Model == "" {
		cfg.Model = a.DefaultModel
	}
	cfg.DocDir = filepath.Clean(dir)
	cfg.UpdatedAt = time.Now().Format(time.RFC3339)
	return cfg, a.Store.SaveConfig(cfg)
}

// Progress returns the latest build progress snapshot.
func (a *App) Progress() store.Progress {
	a.progMu.RLock()
	defer a.progMu.RUnlock()
	return a.prog
}

func (a *App) setProgress(p store.Progress) {
	a.progMu.Lock()
	a.prog = p
	a.progMu.Unlock()
}

// IsBuilding reports whether an index build is running.
func (a *App) IsBuilding() bool {
	a.progMu.RLock()
	defer a.progMu.RUnlock()
	return a.prog.Running
}

var ErrBuildRunning = errors.New("索引正在构建中，请稍候")

// StartBuild runs a build synchronously guarded by buildMu; handlers call it
// in a goroutine and poll Progress().
func (a *App) StartBuild() error {
	if !a.buildMu.TryLock() {
		return ErrBuildRunning
	}
	cfg, err := a.GetConfig()
	if err != nil {
		a.buildMu.Unlock()
		return err
	}
	if cfg.DocDir == "" {
		a.buildMu.Unlock()
		return errors.New("请先配置资料目录")
	}
	go func() {
		defer a.buildMu.Unlock()
		idx, err := index.Build(cfg.DocDir, a.setProgress)
		if err != nil {
			p := a.Progress()
			p.Running = false
			p.Phase = "error"
			p.Message = "索引构建失败: " + err.Error()
			p.EndedAt = time.Now().Format(time.RFC3339)
			a.setProgress(p)
			return
		}
		if err := a.Store.SaveIndex(idx); err != nil {
			p := a.Progress()
			p.Running = false
			p.Phase = "error"
			p.Message = "索引保存失败: " + err.Error()
			a.setProgress(p)
			return
		}
		p := a.Progress()
		p.Running = false
		p.Phase = "done"
		p.Message = "索引构建完成"
		p.EndedAt = time.Now().Format(time.RFC3339)
		a.setProgress(p)
	}()
	return nil
}

// Stale checks index freshness against the current directory.
func (a *App) Stale() (index.StaleReport, store.IndexDoc, error) {
	idx, err := a.Store.LoadIndex()
	if err != nil {
		return index.StaleReport{}, idx, err
	}
	report, err := index.Check(idx)
	return report, idx, err
}

// Search runs keyword extraction (mock model, local fallback) then ranking.
func (a *App) Search(ctx context.Context, query string, limit int) ([]search.Result, []string, string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil, "", errors.New("查询内容不能为空")
	}
	idx, err := a.Store.LoadIndex()
	if err != nil {
		return nil, nil, "", err
	}
	if idx.Root == "" {
		return nil, nil, "", errors.New("索引不存在，请先配置资料目录并建立索引")
	}
	cfg, err := a.GetConfig()
	if err != nil {
		return nil, nil, "", err
	}

	warning := ""
	client := mockllm.NewClient(cfg.ModelURL, cfg.Model)
	keywords, err := client.Keywords(ctx, query)
	if err != nil {
		warning = err.Error() + "，已改用本地分词检索"
	}
	results := a.engine.Score(idx, query, keywords, limit)
	return results, keywords, warning, nil
}

// OpenFile safely serves a file inside the indexed root.
func (a *App) OpenFile(rel string) (string, []byte, error) {
	idx, err := a.Store.LoadIndex()
	if err != nil {
		return "", nil, err
	}
	if idx.Root == "" {
		return "", nil, errors.New("索引不存在")
	}
	clean := filepath.Clean("/" + rel) // reject traversal tokens
	abs := filepath.Join(idx.Root, clean)
	if !strings.HasPrefix(abs, filepath.Clean(idx.Root)+string(os.PathSeparator)) &&
		abs != filepath.Clean(idx.Root) {
		return "", nil, errors.New("非法的文件路径")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", nil, errors.New("文件读取失败: " + filepath.Base(rel))
	}
	return abs, data, nil
}

// SaveSearch persists a retrieval record and returns it with an ID.
func (a *App) SaveSearch(query string, keywords []string, hits []store.Hit) (store.SavedSearch, error) {
	item := store.SavedSearch{
		Query:       query,
		Keywords:    keywords,
		SavedAt:     time.Now(),
		ResultCount: len(hits),
		Results:     hits,
	}
	return a.Store.AddSaved(item)
}
