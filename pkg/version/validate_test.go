package version

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type fakeRepository struct {
	tags          []string
	fetchErr      error
	listErr       error
	headErr       error
	tagCommitErrs map[string]error
	commits       map[string]string
	fetchCalled   bool
}

func (f *fakeRepository) ListTags() ([]string, error) {
	return f.tags, f.listErr
}

func (f *fakeRepository) FetchTags() error {
	f.fetchCalled = true
	return f.fetchErr
}

func (f *fakeRepository) TagCommit(tag string) (string, error) {
	if err := f.tagCommitErrs[tag]; err != nil {
		return "", err
	}
	return f.commits[tag], nil
}

func (f *fakeRepository) HeadCommit() (string, error) {
	if f.headErr != nil {
		return "", f.headErr
	}
	return strings.Repeat("a", 40), nil
}

func (f *fakeRepository) HeadCommitShort() (string, error) {
	if f.headErr != nil {
		return "", f.headErr
	}
	return "aaaaaaa", nil
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		commits:       map[string]string{"v1.2.3": strings.Repeat("b", 40), "v1.3.0-nightly.20261127": strings.Repeat("c", 40)},
		tagCommitErrs: map[string]error{},
	}
}

func TestValidateVersion(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v1.2.9", "v1.10.0", "v2.0.0-rc.1", "v1.10.0.1", "v3.0.0-nightly.20260101", "latest"}
	result, err := ValidateVersion("v1.10.1", ValidateOptions{FetchTags: true}, repo, io.Discard)
	if err != nil {
		t.Fatalf("ValidateVersion() error = %v", err)
	}
	if result.LatestStable != "v1.10.0" || result.TagExists || result.Tag != "v1.10.1" || !repo.fetchCalled {
		t.Fatalf("result = %+v, fetchCalled = %v", result, repo.fetchCalled)
	}
	if result.HeadCommit != strings.Repeat("a", 40) {
		t.Fatalf("head = %q", result.HeadCommit)
	}
}

func TestValidateVersionRejectsDuplicateStable(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v1.2.3"}
	_, err := ValidateVersion("1.2.3", ValidateOptions{}, repo, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "不能重复发布") {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateVersionNightlyOverwritePolicy(t *testing.T) {
	for _, tt := range []struct {
		name    string
		allow   bool
		wantErr bool
	}{
		{name: "reject by default", wantErr: true},
		{name: "allow explicitly", allow: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepository()
			repo.tags = []string{"v1.3.0-nightly.20261127"}
			result, err := ValidateVersion("v1.3.0-nightly.20261127", ValidateOptions{AllowExistingNightly: tt.allow}, repo, io.Discard)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && (!result.TagExists || result.TagCommit != strings.Repeat("c", 40)) {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestValidateVersionDoesNotAllowOtherPrereleaseOverwrite(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v1.2.3-rc.1"}
	_, err := ValidateVersion("v1.2.3-rc.1", ValidateOptions{AllowExistingNightly: true}, repo, io.Discard)
	if err == nil {
		t.Fatal("duplicate rc should fail")
	}
}

func TestValidateVersionRejectsOlderStable(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v1.10.0"}
	_, err := ValidateVersion("v1.9.99", ValidateOptions{}, repo, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "比已有的正式版") {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateVersionAllowsOlderPrerelease(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v2.0.0"}
	if _, err := ValidateVersion("v1.0.0-rc.1", ValidateOptions{}, repo, io.Discard); err != nil {
		t.Fatalf("prerelease should not be compared with stable: %v", err)
	}
}

func TestValidateVersionIgnoresMalformedStableTags(t *testing.T) {
	repo := newFakeRepository()
	repo.tags = []string{"v99.0.0.rc1", "v100.0.0-nightly.20260101", "v88.0.0-hotfix", "v1.2.3"}
	result, err := ValidateVersion("v1.2.4", ValidateOptions{}, repo, io.Discard)
	if err != nil {
		t.Fatalf("ValidateVersion() error = %v", err)
	}
	if result.LatestStable != "v1.2.3" {
		t.Fatalf("latest stable = %q", result.LatestStable)
	}
}

func TestValidateVersionFetchFailureIsBestEffort(t *testing.T) {
	repo := newFakeRepository()
	repo.fetchErr = errors.New("offline")
	var stderr bytes.Buffer
	if _, err := ValidateVersion("v1.2.4", ValidateOptions{FetchTags: true}, repo, &stderr); err != nil {
		t.Fatalf("ValidateVersion() error = %v", err)
	}
	if !strings.Contains(stderr.String(), "拉取远端 tag 失败") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestValidateVersionGitFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		mutate func(*fakeRepository)
	}{
		{name: "list", mutate: func(r *fakeRepository) { r.listErr = errors.New("not a repository") }},
		{name: "head", mutate: func(r *fakeRepository) { r.headErr = errors.New("no HEAD") }},
		{name: "tag commit", mutate: func(r *fakeRepository) {
			r.tags = []string{"v1.2.3"}
			r.tagCommitErrs["v1.2.3"] = errors.New("broken tag")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeRepository()
			tt.mutate(repo)
			if _, err := ValidateVersion("v1.2.3", ValidateOptions{}, repo, io.Discard); err == nil {
				t.Fatal("ValidateVersion() should fail")
			}
		})
	}
}

func TestValidateVersionRequiresResolvedNightlyTag(t *testing.T) {
	if _, err := ValidateVersion("nightly", ValidateOptions{}, newFakeRepository(), io.Discard); err == nil {
		t.Fatal("validate mode should require a concrete nightly tag")
	}
}
