package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestOnline(t *testing.T) {
	if os.Getenv("ONLINE") != "1" {
		t.Skip()
	}
	s := openService("../work/preview")
	var wg sync.WaitGroup
	for _, id := range []string{"jade", "cctv1", "ws01", "mo01", "tw01", "hk01"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := Record{Failures: map[string]int{}}
			items := s.Pool[id]
			for _, c := range items[:min(len(items), 5)] {
				ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
				a, e := check(ctx, c.URL, "")
				stop()
				fmt.Println(id, host(c.URL), a.Speed, a.Rate, e)
				r.Tried++
				if e == nil {
					r.LastGood = now()
					r.Routes = best(append(r.Routes, Route{Candidate: c, Sample: a, OK: 1, Total: 1, Score: score(History{OK: 1, Total: 1}, a), At: now()}))
				} else {
					r.Failures[e.Error()]++
				}
			}
			r.Checked = now()
			s.Lock()
			s.Records[id] = r
			s.save()
			s.Unlock()
		}()
	}
	wg.Wait()
}
func TestGuideFiles(t *testing.T) {
	if os.Getenv("ONLINE") != "1" {
		t.Skip()
	}
	s := openService("../work/preview")
	for _, f := range []string{"CN.full.gz", "HK.full.gz", "TW.full.gz"} {
		b, _ := os.ReadFile("../work/data/" + f)
		g, e := readXML(b)
		fmt.Println(f, len(g), e)
		for k, v := range g {
			s.Shows[k] = v
		}
	}
	atomic("../work/preview/guide.json", s.Shows)
}
