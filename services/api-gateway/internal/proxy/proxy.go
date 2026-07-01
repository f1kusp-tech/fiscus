package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

func New(target, stripPrefix string) (http.Handler, error) {
	u, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	p := httputil.NewSingleHostReverseProxy(u)
	p.Director = func(req *http.Request) {
		req.URL.Scheme = u.Scheme
		req.URL.Host = u.Host
		req.Host = u.Host
		path := strings.TrimPrefix(req.URL.Path, stripPrefix)
		if path == "" {
			path = "/"
		}
		req.URL.Path = path
	}

	return p, nil
}
