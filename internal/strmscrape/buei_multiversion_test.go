package strmscrape

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litepan/internal/mediaorganize/tmdb"
)

// buei:multiversion —— 同一部影片有多个版本（同目录多个 .strm）时，每个 .strm 都要各写一份同名 NFO。

func newMultiVersionMovieWork(t *testing.T, names ...string) workGroup {
	t.Helper()
	root := t.TempDir()
	movie := filepath.Join(root, "哪吒之魔童闹海 (2025)")
	mustMkdir(t, movie)
	entries := make([]strmEntry, 0, len(names))
	for _, name := range names {
		path := filepath.Join(movie, name)
		mustWrite(t, path, "x")
		entries = append(entries, strmEntry{absPath: path, relPath: "哪吒之魔童闹海 (2025)/" + name})
	}
	return workGroup{
		relKey:  "哪吒之魔童闹海 (2025)",
		absDir:  movie,
		entries: entries,
	}
}

func TestWorkNFOPathsCoversEveryStrm(t *testing.T) {
	g := newMultiVersionMovieWork(t, "哪吒之魔童闹海 (2025) - 1080p.strm", "哪吒之魔童闹海 (2025) - 2160p.strm")
	paths := workNFOPaths(g, MediaTypeMovie)
	if len(paths) != 2 {
		t.Fatalf("want 2 nfo paths, got %d: %v", len(paths), paths)
	}
	for _, e := range g.entries {
		want := strings.TrimSuffix(e.absPath, filepath.Ext(e.absPath)) + ".nfo"
		found := false
		for _, p := range paths {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("缺少 %s 对应的 NFO 路径：%v", want, paths)
		}
	}
	// 主元数据路径仍是第一份，供海报/日期/评分等单路径逻辑使用。
	nfo, _ := workMetaPaths(g, MediaTypeMovie)
	if nfo != paths[0] {
		t.Fatalf("workMetaPaths=%s want %s", nfo, paths[0])
	}
}

func TestWorkNFOPathsTVShowStaysSingle(t *testing.T) {
	root := t.TempDir()
	show := filepath.Join(root, "三体 (2023)")
	season := filepath.Join(show, "Season 01")
	mustMkdir(t, season)
	mustWrite(t, filepath.Join(season, "三体.S01E01.1080p.strm"), "x")
	mustWrite(t, filepath.Join(season, "三体.S01E01.2160p.strm"), "x")
	works, err := scanWorks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 1 {
		t.Fatalf("works=%d", len(works))
	}
	paths := workNFOPaths(works[0], MediaTypeTV)
	if len(paths) != 1 || filepath.Base(paths[0]) != "tvshow.nfo" {
		t.Fatalf("tvshow nfo paths=%v", paths)
	}
	// 同一集的两个版本只算一集。
	if total, _ := countTVEpisodeProgress(works[0]); total != 1 {
		t.Fatalf("episode total=%d want 1", total)
	}
}

func TestWorkNeedsScrapeWhenAnyVersionLacksNFO(t *testing.T) {
	g := newMultiVersionMovieWork(t, "哪吒之魔童闹海 (2025) - 1080p.strm", "哪吒之魔童闹海 (2025) - 2160p.strm")
	mustWrite(t, filepath.Join(g.absDir, "哪吒之魔童闹海 (2025) - 1080p.nfo"), "<movie><title>哪吒之魔童闹海</title><tmdbid>980477</tmdbid></movie>\n")
	mustWrite(t, filepath.Join(g.absDir, "poster.jpg"), "x")

	cfg := Settings{}
	if !workNeedsScrapeFromInspection(g, cfg, inspectWork(g)) {
		t.Fatal("还有版本缺 NFO 时应继续刮削")
	}
	mustWrite(t, filepath.Join(g.absDir, "哪吒之魔童闹海 (2025) - 2160p.nfo"), "<movie><title>哪吒之魔童闹海</title><tmdbid>980477</tmdbid></movie>\n")
	if workNeedsScrapeFromInspection(g, cfg, inspectWork(g)) {
		t.Fatal("每个版本都有 NFO 后不应再次刮削")
	}
}

func TestWriteMatchedWritesNFOForEveryVersion(t *testing.T) {
	g := newMultiVersionMovieWork(t, "哪吒之魔童闹海 (2025) - 1080p.strm", "哪吒之魔童闹海 (2025) - 2160p.strm")
	svc := &Service{settings: newScrapeSettings(t, map[string]string{})}
	client := tmdb.NewClient(tmdb.Options{})
	if err := svc.writeMatched(context.Background(), client, g, tmdbInfo{
		TMDBID:    "980477",
		Title:     "哪吒之魔童闹海",
		Plot:      "简介",
		MediaType: MediaTypeMovie,
	}, true); err != nil {
		t.Fatal(err)
	}
	for _, e := range g.entries {
		path := strings.TrimSuffix(e.absPath, filepath.Ext(e.absPath)) + ".nfo"
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("未生成 %s：%v", path, err)
		}
		text := string(data)
		if !strings.Contains(text, "<movie>") || !strings.Contains(text, "<tmdbid>980477</tmdbid>") || !strings.Contains(text, "<title>哪吒之魔童闹海</title>") {
			t.Fatalf("%s 内容不正确：%s", path, text)
		}
	}
}
