package editor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jzes/InkFeed/internal/news"
)

type readerFunc func(context.Context, string, int) ([]news.News, error)

func (read readerFunc) Read(ctx context.Context, sourceURL string, limit int) ([]news.News, error) {
	return read(ctx, sourceURL, limit)
}

type designerFunc func([]news.News) (string, error)

func (design designerFunc) Design(articles []news.News) (string, error) {
	return design(articles)
}

type printerFunc func(context.Context, string, string) error

func (print printerFunc) Print(ctx context.Context, document, path string) error {
	return print(ctx, document, path)
}

type delivererFunc func(context.Context, string) error

func (send delivererFunc) Send(ctx context.Context, path string) error {
	return send(ctx, path)
}

func TestProduce(t *testing.T) {
	sourceFailure := errors.New("source unavailable")
	for _, test := range []struct {
		name    string
		failing bool
		calls   []string
		limits  []int
		titles  []string
	}{
		{"limit across feeds", false, []string{"first", "second"}, []int{3, 1}, []string{"first-0", "first-1", "second-0"}},
		{"continue after failure", true, []string{"first", "second", "third"}, []int{3, 3, 1}, []string{"second-0", "second-1", "third-0"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls []string
			var limits []int
			var contexts []context.Context
			reader := readerFunc(func(feedContext context.Context, sourceURL string, limit int) ([]news.News, error) {
				calls = append(calls, sourceURL)
				limits = append(limits, limit)
				contexts = append(contexts, feedContext)
				assertLiveTimeout(t, feedContext, feedReadTimeout)
				if test.failing && sourceURL == "first" {
					return nil, sourceFailure
				}
				var articles []news.News
				for index := range min(limit, 2) {
					articles = append(articles, news.News{Title: fmt.Sprintf("%s-%d", sourceURL, index)})
				}
				return articles, nil
			})
			var designed []news.News
			designer := designerFunc(func(articles []news.News) (string, error) {
				designed = articles
				calls = append(calls, "design")
				return "document", nil
			})
			printer := printerFunc(func(printContext context.Context, document, path string) error {
				assertLiveTimeout(t, printContext, editionPrintTimeout)
				contexts = append(contexts, printContext)
				calls = append(calls, "print")
				if document != "document" || path != "edition.pdf" {
					t.Fatal("printer did not receive the designed document and requested path")
				}
				return nil
			})
			deliverer := delivererFunc(func(context.Context, string) error {
				t.Fatal("Produce must not send an edition")
				return nil
			})
			editor := New(reader, designer, printer, deliverer)
			edition, err := editor.Produce(context.Background(), Request{
				FeedURLs: []string{"first", "second", "third", "unused"}, MaxArticles: 3, OutputPath: "edition.pdf",
			})
			if err != nil {
				t.Fatal(err)
			}
			if test.failing {
				if !errors.Is(edition.Err(), ErrIncompleteFeeds) || !errors.Is(edition.Err(), sourceFailure) ||
					len(edition.FeedErrors) != 1 {
					t.Fatalf("feed causes not preserved: %v", edition.Err())
				}
			} else if edition.Err() != nil {
				t.Fatal(edition.Err())
			}
			var titles []string
			for _, article := range edition.Articles {
				titles = append(titles, article.Title)
			}
			wantCalls := append(append([]string{}, test.calls...), "design", "print")
			if !reflect.DeepEqual(calls, wantCalls) || !reflect.DeepEqual(limits, test.limits) ||
				!reflect.DeepEqual(titles, test.titles) || !reflect.DeepEqual(designed, edition.Articles) ||
				edition.OutputPath != "edition.pdf" {
				t.Fatalf("unexpected edition: calls=%v limits=%v titles=%v path=%q", calls, limits, titles, edition.OutputPath)
			}
			for _, operationContext := range contexts {
				if !errors.Is(operationContext.Err(), context.Canceled) {
					t.Fatal("operation context was not released")
				}
			}
		})
	}
}

func TestProduceFailures(t *testing.T) {
	sourceFailure := errors.New("feed failed")
	designFailure := errors.New("design failed")
	printFailure := &os.PathError{Op: "write", Path: "edition.pdf", Err: os.ErrPermission}
	for _, test := range []struct {
		name          string
		allFeedsFail  bool
		designFailure error
		printFailure  error
		want          error
		wantPrint     bool
	}{
		{"all feeds fail", true, designFailure, nil, designFailure, false},
		{"design failure after partial feeds", false, designFailure, nil, designFailure, false},
		{"printing failure after partial feeds", false, nil, printFailure, os.ErrPermission, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := readerFunc(func(_ context.Context, sourceURL string, _ int) ([]news.News, error) {
				if sourceURL == "failed" || test.allFeedsFail {
					return nil, sourceFailure
				}
				return []news.News{{Title: "Article"}}, nil
			})
			designer := designerFunc(func(articles []news.News) (string, error) {
				if test.allFeedsFail && len(articles) != 0 {
					t.Fatal("failed feeds yielded articles")
				}
				return "document", test.designFailure
			})
			printed := false
			printer := printerFunc(func(context.Context, string, string) error {
				printed = true
				return test.printFailure
			})
			editor := New(reader, designer, printer, nil)
			edition, err := editor.Produce(context.Background(), Request{
				FeedURLs: []string{"failed", "working"}, MaxArticles: 3, OutputPath: "edition.pdf",
			})
			if !errors.Is(err, ErrIncompleteFeeds) || !errors.Is(err, sourceFailure) || !errors.Is(err, test.want) {
				t.Fatalf("production lost an error cause: %v", err)
			}
			if test.printFailure != nil {
				var pathError *os.PathError
				if !errors.As(err, &pathError) {
					t.Fatalf("production lost the typed print error: %v", err)
				}
			}
			if printed != test.wantPrint || edition.OutputPath != "" {
				t.Fatal("production reported success after a failure")
			}
		})
	}
}

func TestProduceCancellation(t *testing.T) {
	for _, duringRead := range []bool{false, true} {
		name := "already canceled"
		if duringRead {
			name = "canceled during read"
		}
		t.Run(name, func(t *testing.T) {
			productionContext, cancel := context.WithCancel(context.Background())
			defer cancel()
			if !duringRead {
				cancel()
			}
			readCalls := 0
			reader := readerFunc(func(feedContext context.Context, _ string, _ int) ([]news.News, error) {
				readCalls++
				cancel()
				if !errors.Is(feedContext.Err(), context.Canceled) {
					t.Fatal("caller cancellation did not reach the reader")
				}
				return nil, feedContext.Err()
			})
			designer := designerFunc(func([]news.News) (string, error) {
				t.Fatal("canceled production reached the designer")
				return "", nil
			})
			printer := printerFunc(func(context.Context, string, string) error {
				t.Fatal("canceled production reached the printer")
				return nil
			})
			editor := New(reader, designer, printer, nil)
			_, err := editor.Produce(productionContext, Request{
				FeedURLs: []string{"first", "second"}, MaxArticles: 3, OutputPath: "edition.pdf",
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
			wantCalls := 0
			if duringRead {
				wantCalls = 1
			}
			if readCalls != wantCalls {
				t.Fatalf("got %d read calls, want %d", readCalls, wantCalls)
			}
		})
	}
}

func TestPublish(t *testing.T) {
	sendFailure := errors.New("delivery refused")
	for _, test := range []struct {
		name             string
		missingEdition   bool
		missingDeliverer bool
		canceled         bool
		sendFailure      error
		want             error
		wantSend         bool
	}{
		{name: "publish existing edition", wantSend: true},
		{name: "send failure", sendFailure: sendFailure, want: sendFailure, wantSend: true},
		{name: "edition required", missingEdition: true, want: ErrEditionRequired},
		{name: "deliverer required", missingDeliverer: true, want: ErrDelivererRequired},
		{name: "canceled publication", canceled: true, want: context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := readerFunc(func(context.Context, string, int) ([]news.News, error) {
				t.Fatal("Publish must not collect articles")
				return nil, nil
			})
			designer := designerFunc(func([]news.News) (string, error) {
				t.Fatal("Publish must not design the edition")
				return "", nil
			})
			printer := printerFunc(func(context.Context, string, string) error {
				t.Fatal("Publish must not regenerate the PDF")
				return nil
			})
			var sendContext context.Context
			var deliverer Deliverer = delivererFunc(func(operationContext context.Context, path string) error {
				sendContext = operationContext
				assertLiveTimeout(t, operationContext, editionSendTimeout)
				if path != "edition.pdf" {
					t.Fatalf("unexpected publication path: %q", path)
				}
				return test.sendFailure
			})
			if test.missingDeliverer {
				deliverer = nil
			}
			edition := Edition{OutputPath: "edition.pdf", FeedErrors: []error{errors.New("partial feed")}}
			if test.missingEdition {
				edition.OutputPath = ""
			}
			publicationContext, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.canceled {
				cancel()
			}
			editor := New(reader, designer, printer, deliverer)
			err := editor.Publish(publicationContext, edition)
			if !errors.Is(err, test.want) {
				t.Fatalf("got %v, want %v", err, test.want)
			}
			if (sendContext != nil) != test.wantSend {
				t.Fatal("unexpected delivery execution")
			}
			if sendContext != nil && !errors.Is(sendContext.Err(), context.Canceled) {
				t.Fatal("send context was not released")
			}
		})
	}
}

func TestProduceCancellationDuringPrint(t *testing.T) {
	productionContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := readerFunc(func(context.Context, string, int) ([]news.News, error) {
		return []news.News{{Title: "Article"}}, nil
	})
	designer := designerFunc(func([]news.News) (string, error) { return "document", nil })
	printer := printerFunc(func(printContext context.Context, _, _ string) error {
		cancel()
		return printContext.Err()
	})
	editor := New(reader, designer, printer, nil)
	edition, err := editor.Produce(productionContext, Request{
		FeedURLs: []string{"source"}, MaxArticles: 1, OutputPath: "edition.pdf",
	})
	if !errors.Is(err, context.Canceled) || edition.OutputPath != "" {
		t.Fatalf("printing did not propagate cancellation: %v", err)
	}
}

func TestPublishCancellationDuringSend(t *testing.T) {
	publicationContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	deliverer := delivererFunc(func(sendContext context.Context, _ string) error {
		cancel()
		return sendContext.Err()
	})
	// Publishing an existing edition must not require production dependencies.
	editor := New(nil, nil, nil, deliverer)
	err := editor.Publish(publicationContext, Edition{OutputPath: "edition.pdf"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("publication did not propagate cancellation: %v", err)
	}
}

func assertLiveTimeout(t *testing.T, operationContext context.Context, timeout time.Duration) {
	t.Helper()
	deadline, ok := operationContext.Deadline()
	if !ok || time.Until(deadline) > timeout || time.Until(deadline) <= 0 {
		t.Fatal("operation context must have a live timeout")
	}
}
