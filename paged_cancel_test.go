package onerender

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// afterPolls is a context that is done once it has been asked left times.
type afterPolls struct {
	context.Context
	left, asked int
}

func (c *afterPolls) Err() error {
	if c.asked++; c.asked > c.left {
		return context.Canceled
	}
	return nil
}

// The layout inside pagination stops with the context, also when the page was
// laid out before and everything fits on one page.
func TestPaginateContextCancelsItsLayout(t *testing.T) {
	p := newTestPage(t, "<!DOCTYPE html><body>"+strings.Repeat("<div></div>", 20000), 800, 600)
	for _, left := range []int{0, 1, 20} {
		ctx := &afterPolls{Context: context.Background(), left: left}
		d, err := p.PaginateContext(ctx, PagedOptions{})
		if !errors.Is(err, context.Canceled) || len(d.Pages) != 0 {
			t.Fatalf("cancelled after %d polls: %d pages, error %v", left, len(d.Pages), err)
		}
		// The first poll that answers done is the last one made.
		if ctx.asked > left+1 {
			t.Errorf("cancelled after %d polls: asked %d times", left, ctx.asked)
		}
	}
}

// Cancellation at any of its polls leaves no pages and a page that paginates
// and lays out as before.
func TestPaginateContextCancelledAnywhere(t *testing.T) {
	src := `<!DOCTYPE html><style>@page{size:300px 300px;margin:20px;@bottom-center{content:counter(page) " of " counter(pages)}}
@page:first{size:400px 300px}h1{string-set:title content()}@page{@top-center{content:string(title)}}
.c{columns:2}.a{position:absolute;top:700px}.f{display:flex;flex-direction:column}</style><body>` +
		`<h1>Title</h1>` + strings.Repeat("<p>words on a line</p>", 40) + `<div class=c>` + strings.Repeat("<p>in columns</p>", 30) +
		`</div><div class=f>` + strings.Repeat("<p>an item</p>", 20) + `</div><div class=a>abs</div>`
	fresh := newTestPage(t, src, 800, 600)
	want := len(fresh.Paginate(PagedOptions{}).Pages)
	fresh.Layout()
	height := fresh.root.H
	p := newTestPage(t, src, 800, 600)
	for left := 0; ; left++ {
		if left > 5000 {
			t.Fatal("pagination never finished")
		}
		ctx := &afterPolls{Context: context.Background(), left: left}
		d, err := p.PaginateContext(ctx, PagedOptions{})
		if err == nil {
			if len(d.Pages) != want {
				t.Fatalf("after %d cancelled calls: %d pages, want %d", left, len(d.Pages), want)
			}
			t.Logf("cancelled at each of %d polls, %d pages", left, want)
			break
		}
		if !errors.Is(err, context.Canceled) || len(d.Pages) != 0 {
			t.Fatalf("cancelled after %d polls: %d pages, error %v", left, len(d.Pages), err)
		}
	}
	p.Layout()
	if p.root.H != height {
		t.Errorf("screen layout is %g high, want %g", p.root.H, height)
	}
}
