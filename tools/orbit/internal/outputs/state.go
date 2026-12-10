package outputs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/carrier"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type StateReader interface {
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type StateProvider struct {
	Manifest  *manifest.Manifest
	NewClient func(plane string, backend driver.Backend) (StateReader, error)

	mu       sync.Mutex
	cache    map[string]map[string]json.RawMessage
	inflight map[string]chan struct{}
}

func (p *StateProvider) Lookup(ctx context.Context, plane, account, stack, output, item string) (string, bool, error) {
	all, err := p.outputs(ctx, plane, account, stack)
	if err != nil {
		return "", false, err
	}
	raw, ok := all[output]
	if !ok {
		return "", false, nil
	}
	var values map[string]string
	if err := json.Unmarshal(raw, &values); err != nil {
		return "", false, fmt.Errorf("output %s in stack %s is not a map of strings (catalog drift?): %w", output, stack, err)
	}
	value, ok := values[item]
	if !ok || value == "" {
		return "", false, nil
	}
	return value, true, nil
}

// Invalidate drops cached outputs for one stack (all planes/accounts),
// e.g. after a successful apply rewrote its state.
func (p *StateProvider) Invalidate(stackName string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	suffix := "\x00" + stackName
	for key := range p.cache {
		if strings.HasSuffix(key, suffix) {
			delete(p.cache, key)
		}
	}
}

func cacheKey(plane, account, stackName string) string {
	return plane + "\x00" + account + "\x00" + stackName
}

func (p *StateProvider) outputs(ctx context.Context, plane, account, stackName string) (map[string]json.RawMessage, error) {
	key := cacheKey(plane, account, stackName)
	for {
		p.mu.Lock()
		cached, hit := p.cache[key]
		done, flying := p.inflight[key]
		if !flying && !hit {
			if p.inflight == nil {
				p.inflight = map[string]chan struct{}{}
			}
			done = make(chan struct{})
			p.inflight[key] = done
		}
		p.mu.Unlock()
		if hit {
			return cached, nil
		}
		if flying {
			<-done
			continue
		}
		defer func() {
			p.mu.Lock()
			delete(p.inflight, key)
			close(done)
			p.mu.Unlock()
		}()
		break
	}
	stack, ok := p.Manifest.StackNamed(stackName)
	if !ok {
		return nil, fmt.Errorf("stack %q is not in the catalog", stackName)
	}
	backend := driver.BackendFor(p.Manifest, stack, plane, account)
	client, err := p.client(plane, backend)
	if err != nil {
		return nil, err
	}
	output, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(backend.Bucket),
		Key:    aws.String(backend.Key),
	})
	if err != nil {
		if isNotFound(err) {
			empty := map[string]json.RawMessage{}
			p.store(key, empty)
			return empty, nil
		}
		return nil, fmt.Errorf("read state for %s: %w", stackName, err)
	}
	if output.Body == nil {
		return nil, fmt.Errorf("read state for %s: empty response body", stackName)
	}
	defer output.Body.Close()
	body, err := io.ReadAll(io.LimitReader(output.Body, (16<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("read state for %s: %w", stackName, err)
	}
	if len(body) > 16<<20 {
		return nil, fmt.Errorf("read state for %s: state exceeds 16MiB", stackName)
	}
	var state struct {
		Outputs map[string]struct {
			Value json.RawMessage `json:"value"`
		} `json:"outputs"`
	}
	if err := json.Unmarshal(body, &state); err != nil {
		return nil, fmt.Errorf("decode state for %s: %w", stackName, err)
	}
	all := make(map[string]json.RawMessage, len(state.Outputs))
	for name, entry := range state.Outputs {
		raw := entry.Value
		if len(raw) == 0 {
			raw = json.RawMessage("null")
		}
		all[name] = raw
	}
	p.store(key, all)
	return all, nil
}

func (p *StateProvider) store(key string, all map[string]json.RawMessage) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cache == nil {
		p.cache = map[string]map[string]json.RawMessage{}
	}
	p.cache[key] = all
}

func (p *StateProvider) client(plane string, backend driver.Backend) (StateReader, error) {
	if p.NewClient != nil {
		return p.NewClient(plane, backend)
	}
	return newS3Client(plane, backend)
}

func newS3Client(plane string, backend driver.Backend) (StateReader, error) {
	cfg := aws.Config{Region: backend.Region}
	var opts []func(*s3.Options)
	if backend.Endpoint != "" {
		cfg.Credentials = carrier.EnvCredentials(plane, nil)
		opts = append(opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(backend.Endpoint)
			o.UsePathStyle = true
		})
	}
	return s3.NewFromConfig(cfg, opts...), nil
}

func isNotFound(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "NoSuchBucket" || code == "NoSuchKey" || code == "NotFound" {
			return true
		}
	}
	var responseErr *smithyhttp.ResponseError
	return errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == 404
}
