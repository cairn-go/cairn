package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/cairn-go/cairn/tools/internal/archives"
)

// release publishes one version, from the commit that is checked out.
type release struct {
	version   string
	changelog string
	// repository is the one on GitHub, as owner/name.
	repository string
	// command runs git, npm and gh.
	command func(ctx context.Context, input, name string, args ...string) (string, error)
	npm     npm
	// patience is how long npm may take to show what it was given, and pause the time
	// between two looks.
	patience, pause time.Duration
}

// state is what is known of a version that can be published.
type state struct {
	commit string
	// tagged says that an earlier run has created the tag, on this commit.
	tagged bool
	notes  string
}

func (r release) tag() string { return "v" + r.version }

func (r release) isPreRelease() bool { return semver.Prerelease(r.tag()) != "" }

// check refuses a number that cannot be published from this commit.
func (r release) check(ctx context.Context) (state, error) {
	tag := r.tag()
	// Canonical leaves out what follows a "+", which npm ignores.
	if semver.Canonical(tag) != tag {
		return state{}, fmt.Errorf("%q is not a version such as 0.1.0 or 0.1.0-rc.1", r.version)
	}
	if major := semver.Major(tag); major != "v0" && major != "v1" {
		return state{}, fmt.Errorf("from v2 on, the path of a Go module ends with its major version: %s needs it changed first", tag)
	}
	notes, err := notesOf(r.changelog, r.version)
	if err != nil {
		return state{}, err
	}

	commit, err := r.command(ctx, "", "git", "rev-parse", "HEAD")
	if err != nil {
		return state{}, err
	}
	found := state{commit: strings.TrimSpace(commit), notes: notes}
	list, err := r.command(ctx, "", "git", "ls-remote", "--tags", "origin")
	if err != nil {
		return state{}, err
	}
	tags := tagsOf(list)
	if at, exists := tags[tag]; exists {
		if at != found.commit {
			return state{}, fmt.Errorf("%s exists already, on the commit %s and not on %s: a number is never reused, take the next one", tag, at, found.commit)
		}
		found.tagged = true
		return found, nil
	}
	for other := range tags {
		if semver.Compare(other, tag) >= 0 {
			return state{}, fmt.Errorf("%s exists already, and %s is not above it", other, tag)
		}
	}
	return found, nil
}

// tagsOf reads the versions among what "git ls-remote --tags" lists, with their commits.
func tagsOf(list string) map[string]string {
	tags := map[string]string{}
	for line := range strings.Lines(list) {
		commit, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		name, peeled := strings.CutSuffix(strings.TrimPrefix(ref, "refs/tags/"), "^{}")
		if !semver.IsValid(name) {
			continue
		}
		// An annotated tag comes twice, the second time with the commit that it is on.
		if _, seen := tags[name]; !seen || peeled {
			tags[name] = commit
		}
	}
	return tags
}

// publish publishes the version, or what an earlier run of it has left out.
func (r release) publish(ctx context.Context, folder string) error {
	found, err := r.check(ctx)
	if err != nil {
		return err
	}
	packages, err := archives.Read(folder, r.version)
	if err != nil {
		return err
	}
	missing, err := r.missing(ctx, packages)
	if err != nil {
		return fmt.Errorf("nothing was published by this run: %w", err)
	}

	// Nothing of what comes next can be taken back.
	if !found.tagged {
		say("create the tag %s on %s", r.tag(), found.commit)
		if _, err := r.command(ctx, "", "gh", "api", "--method", "POST", "repos/"+r.repository+"/git/refs",
			"--raw-field", "ref=refs/tags/"+r.tag(), "--raw-field", "sha="+found.commit); err != nil {
			return err
		}
	}
	for _, one := range missing {
		say("publish %s", one.Name)
		args := []string{"publish", one.Path, "--access", "public"}
		if r.isPreRelease() {
			// What is installed by default is under the tag "latest", which stays as it is.
			args = append(args, "--tag", "next")
		}
		if _, err := r.command(ctx, "", "npm", args...); err != nil {
			return fmt.Errorf("%s is not published, run this again: %w", one.Name, err)
		}
	}
	for _, one := range packages {
		if err := r.appears(ctx, one); err != nil {
			return err
		}
	}
	return r.announce(ctx, found.notes)
}

// missing returns the packages that npm does not have at this version, once sure that it
// will take them. It looks at them all, to report every problem at once.
func (r release) missing(ctx context.Context, packages []archives.Package) ([]archives.Package, error) {
	var missing []archives.Package
	var problems []error
	for _, one := range packages {
		published, err := r.published(ctx, one)
		if err == nil && !published {
			missing = append(missing, one)
			err = r.npm.trusts(ctx, one.Name)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", one.Name, err))
		}
	}
	return missing, errors.Join(problems...)
}

// published tells whether npm has this archive. It is an error for npm to have another one
// under the same number.
func (r release) published(ctx context.Context, one archives.Package) (bool, error) {
	integrity, err := r.npm.integrity(ctx, one.Name, r.version)
	if err != nil || integrity == "" {
		return false, err
	}
	if integrity != one.Integrity() {
		return false, fmt.Errorf("npm has another content under %s: a number is never reused, take the next one", r.version)
	}
	return true, nil
}

// appears waits for npm to serve a package that it has taken.
func (r release) appears(ctx context.Context, one archives.Package) error {
	ctx, cancel := context.WithTimeout(ctx, r.patience)
	defer cancel()
	for {
		published, err := r.published(ctx, one)
		if published {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(fmt.Errorf("npm does not show %s yet, run this again later", one.Name), err)
		case <-time.After(r.pause):
		}
	}
}

// announce publishes the notes, unless an earlier run has.
func (r release) announce(ctx context.Context, notes string) error {
	releases, err := r.command(ctx, "", "gh", "api", "--paginate", "repos/"+r.repository+"/releases", "--jq", ".[].tag_name")
	if err != nil {
		return err
	}
	for name := range strings.Lines(releases) {
		if strings.TrimSpace(name) == r.tag() {
			return nil
		}
	}
	say("publish the notes of %s", r.tag())
	args := []string{"release", "create", r.tag(), "--repo", r.repository, "--verify-tag", "--title", r.tag(), "--notes-file", "-"}
	if r.isPreRelease() {
		args = append(args, "--prerelease")
	}
	_, err = r.command(ctx, notes, "gh", args...)
	return err
}

func say(format string, values ...any) { fmt.Printf("release: "+format+"\n", values...) }
