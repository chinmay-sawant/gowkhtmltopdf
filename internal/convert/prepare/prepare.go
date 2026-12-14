// Package prepare owns the shared document resource context and simplify-DOM
// options used by both the PDF and image conversion pipelines.
package prepare

import (
	"context"
	"errors"
	"fmt"

	"github.com/chinmay-sawant/gowkhtmltopdf/internal/errs"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/load"
	"github.com/chinmay-sawant/gowkhtmltopdf/internal/settings"
)

var (
	errNoResourceLoader = errors.New("convert: resource context has no loader")
	errNilContext       = errs.ErrNilContext
)

// ResourceContext wraps one load.ResourceContext so PDF and image pipelines
// share the same ACL, base URL, and per-page load policy when fetching
// subresources (stylesheets, fonts, images) for Blinkless.
type ResourceContext struct {
	resource load.ResourceContext
	ready    bool

	// Deprecated: compatibility snapshot; use Bound() or Fetch().
	Loader *load.Loader
	// Deprecated: compatibility snapshot; use Bound() or Fetch().
	Base string
	// Deprecated: compatibility snapshot; use Bound() or Fetch().
	Load settings.LoadPage
}

// NewResourceContext creates the resource seam shared by PDF and image
// conversion. A nil loader produces a degraded context whose Fetch fails with
// errNoResourceLoader.
func NewResourceContext(loader *load.Loader, base string, loadPage settings.LoadPage) ResourceContext {
	resources := ResourceContext{ //nolint:exhaustruct // compatibility snapshots are populated below
		Loader: loader,
		Base:   base,
		Load:   loadPage,
		ready:  loader != nil,
	}

	if loader != nil {
		resource := &load.Resource{Base: base} //nolint:exhaustruct // base-only resource reference
		resources.resource = loader.ForResource(resource, loadPage)
	}

	return resources
}

// Bound is the authoritative load seam (not the deprecated snapshot fields).
func (r ResourceContext) Bound() load.ResourceContext {
	return r.resource
}

// Fetch resolves and loads a document-relative subresource.
func (r ResourceContext) Fetch(ctx context.Context, ref string) (*load.Resource, error) {
	if !r.ready {
		return nil, errNoResourceLoader
	}

	if ctx == nil {
		return nil, errNilContext
	}

	res, err := r.resource.Fetch(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("fetch %q: %w", ref, err)
	}

	return res, nil
}

// Options carries the shared viewport, media, and SimplifyDOM settings built
// from global, image, and object Web layers.
type Options struct {
	ViewportW       float64
	ViewportH       float64
	MediaType       string
	ObjectIndex     int
	SimplifyDOM     bool
	SimplifyProfile string
}
