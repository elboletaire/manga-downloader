package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elboletaire/manga-downloader/tools/pal/internal/asc"
	"github.com/elboletaire/manga-downloader/tools/pal/internal/checklist"
)

// bundleID is the app's bundle ID, as scripts/ios-pal.sh has it.
const bundleID = "com.github.elboletaire.mangadownloader"

// websiteWorkflow is dispatched on master once the package is attached.
const websiteWorkflow = "pages.yaml"

// Version states (appVersionState) and submission states that the pass reads.
const (
	stPrepare                   = "PREPARE_FOR_SUBMISSION"
	stReadyForReview            = "READY_FOR_REVIEW"
	stWaiting                   = "WAITING_FOR_REVIEW"
	stInReview                  = "IN_REVIEW"
	stUnresolved                = "UNRESOLVED_ISSUES"
	stRejected                  = "REJECTED"
	stMetadataRejected          = "METADATA_REJECTED"
	stInvalidBinary             = "INVALID_BINARY"
	stDeveloperRejected         = "DEVELOPER_REJECTED"
	stAccepted                  = "ACCEPTED"
	stReadyForDistribution      = "READY_FOR_DISTRIBUTION"
	stProcessingForDistribution = "PROCESSING_FOR_DISTRIBUTION"
	stPendingDeveloperRelease   = "PENDING_DEVELOPER_RELEASE"
)

// Build processing states, and the review settings every version the pass touches gets.
const (
	buildValid         = "VALID"
	buildFailed        = "FAILED"
	buildInvalid       = "INVALID"
	reviewNotarization = "NOTARIZATION"
	releaseManual      = "MANUAL"
)

// skillURL is the altstore-pal skill, linked from the comments.
const skillURL = "https://github.com/%s/blob/master/.agents/skills/altstore-pal/SKILL.md"

// FetchAttach fetches the alternative distribution package adpID and attaches it to the release of tag.
type FetchAttach func(ctx context.Context, adpID, tag string) error

// logger writes one line per decision.
type logger func(format string, args ...any)

// reconciler is one pass over a release. It reads App Store Connect, moves the release one step, and returns what the
// checklist has to record.
type reconciler struct {
	asc     *asc.Client
	gh      *checklist.GitHub
	attach  FetchAttach
	dryRun  bool
	owner   string // mentioned in comments
	skill   string // the altstore-pal skill's URL, for comments
	log     logger
	tag     string
	version string
	app     string
	boxes   map[string]bool // the PAL boxes as the checklist had them when the pass started
	skipped bool            // a dry run refused a write, so the steps that read it back are skipped
}

// outcome is what a pass records on the checklist: the boxes to tick, the status line, one comment, and whether the
// release is published, which closes the issue once no box is left. err is returned after the record is saved.
type outcome struct {
	status    string
	ticks     []string
	alert     *alert
	published bool
	err       error
}

// alert is a comment, posted once per key. hold also stops the hourly passes until a manual run clears it.
type alert struct {
	key, text string
	hold      bool
}

func newAlert(owner, key, text string, hold bool) *alert {
	return &alert{key: key, text: "@" + owner + ": " + text, hold: hold}
}

// snapshot is what the pass read from App Store Connect before it wrote anything.
type snapshot struct {
	builds   []asc.Build
	versions []asc.Version
	subs     []asc.Submission
}

// run makes one pass over the release. It returns 0 when the pass finished, waited, or hit a transient error the next
// pass retries, and 1 when it couldn't handle something.
func (r *reconciler) run(ctx context.Context, submit bool) int {
	iss, err := loadChecklist(ctx, r.gh, r.tag)
	if err != nil {
		r.log("error: %v", err)
		return 1
	}
	r.boxes, _, _ = checklist.Parse(iss.Body)
	o := r.pass(ctx, submit)
	if o.status != "" {
		r.log("%s: %s", r.version, o.status)
	}
	if err := save(ctx, r.gh, iss.Number, o, r.log); err != nil {
		r.log("error: saving the checklist: %v", err)
		return 1
	}
	if o.err == nil {
		return 0
	}
	if asc.IsTransient(o.err) {
		r.log("warning: %v; the next pass retries", o.err)
		return 0
	}
	r.log("error: %v", o.err)
	return 1
}

// loadChecklist returns the checklist of tag, which must exist and carry its PAL section.
func loadChecklist(ctx context.Context, gh *checklist.GitHub, tag string) (*checklist.Issue, error) {
	iss, err := gh.ForTag(ctx, tag)
	if err != nil {
		return nil, err
	}
	if iss == nil {
		return nil, fmt.Errorf("no checklist issue for %s", tag)
	}
	if _, _, ok := checklist.Parse(iss.Body); !ok {
		return nil, fmt.Errorf("issue %d has no readable AltStore PAL section", iss.Number)
	}
	return iss, nil
}

// pass decides what the release needs next and does its App Store Connect steps. Each step reads Apple's state, never
// the boxes, so a step done by hand between two passes is taken as it is.
func (r *reconciler) pass(ctx context.Context, submit bool) outcome {
	var o outcome
	app, err := r.asc.AppID(ctx, bundleID)
	if err != nil {
		return r.fail(o, err, "app")
	}
	r.app = app
	var snap snapshot
	if snap.builds, err = r.asc.Builds(ctx, app, r.version); err != nil {
		return r.fail(o, err, "builds")
	}
	if len(snap.builds) == 0 {
		o.status = "waiting for the upload"
		return o
	}
	newest := snap.builds[0]
	switch newest.ProcessingState {
	case buildFailed, buildInvalid:
		o.status = fmt.Sprintf("Apple could not process build %s, see the comment", newest.Number)
		o.alert = newAlert(r.owner, fmt.Sprintf("build-invalid:%s:%s", r.version, newest.Number),
			fmt.Sprintf("Apple could not process build %s of %s. Upload a new build with a higher number, then run AltStore PAL by hand; it holds until then.", newest.Number, r.version), true)
		return o
	case buildValid:
	default:
		o.status = "Apple is processing the build"
		return o
	}
	if snap.versions, err = r.asc.Versions(ctx, app); err != nil {
		return r.fail(o, err, "versions")
	}
	if snap.subs, err = r.asc.Submissions(ctx, app); err != nil {
		return r.fail(o, err, "submissions")
	}
	mine := findVersion(snap.versions, r.version)
	if mine != nil {
		if inState(snap.subs, mine.ID, stUnresolved) {
			return r.rejected(o)
		}
		pkg, ok, err := r.asc.PackageID(ctx, mine.ID)
		if err != nil {
			return r.fail(o, err, "package")
		}
		if ok {
			return r.publish(ctx, o, pkg)
		}
		switch mine.State {
		case stWaiting, stInReview:
			o.ticks = append(o.ticks, checklist.BoxSubmit)
			o.status = "with Apple"
			return o
		case stRejected, stMetadataRejected, stInvalidBinary:
			return r.rejected(o)
		case stDeveloperRejected:
			o.status = "removed from review, not resubmitted"
			return o
		case stAccepted, stReadyForDistribution, stProcessingForDistribution, stPendingDeveloperRelease:
			o.status = "accepted, waiting for Apple's package"
			return o
		case stPrepare, stReadyForReview:
		default:
			return r.halt(o, fmt.Errorf("version %s is in a state this pass doesn't handle", r.version), "error:state",
				fmt.Sprintf("App Store Connect shows a state for %s that this pass doesn't handle. The pass holds: look at the version in [App Store Connect](https://appstoreconnect.apple.com), then run AltStore PAL by hand.", r.version))
		}
	}
	if blocker := r.blocker(snap.versions, snap.subs); blocker != nil {
		o.status = fmt.Sprintf("waiting for %s in Apple's review", blocker.VersionString)
		o.alert = newAlert(r.owner, "blocked-by:"+blocker.VersionString,
			fmt.Sprintf("%s waits for %s in Apple's review, so nothing is prepared for it yet. The pass picks it up after that review.", r.version, blocker.VersionString), false)
		return o
	}
	notes, _, _, err := r.gh.Release(ctx, r.tag)
	if err != nil {
		o.err = err
		return o
	}
	return r.prepare(ctx, o, submit, checklist.WhatsNew(notes), snap, mine)
}

// prepare makes the version of the release exist, carry the newest usable build, What's New and the notarization
// settings, and reads it back before anything says it is ready or sends it to review.
func (r *reconciler) prepare(ctx context.Context, o outcome, submit bool, whatsNew string, snap snapshot, mine *asc.Version) outcome {
	target := mine
	if target == nil {
		if old := r.renamable(snap.versions, snap.subs); old != nil {
			v, err := r.asc.UpdateVersion(ctx, old.ID, r.version)
			if r.dry(fmt.Sprintf("rename %s to %s", old.VersionString, r.version), err) {
				return r.dryStop(o)
			}
			if err != nil {
				return r.fail(o, err, "prepare")
			}
			target = &v
		} else {
			v, err := r.asc.CreateVersion(ctx, r.app, r.version)
			if r.dry("create version "+r.version, err) {
				return r.dryStop(o)
			}
			if err != nil {
				return r.fail(o, err, "prepare")
			}
			target = &v
		}
	}
	if target.ReviewType != reviewNotarization || target.ReleaseType != releaseManual {
		_, err := r.asc.UpdateVersion(ctx, target.ID, "")
		if err != nil && !r.dry("set "+r.version+" to a notarization with a manual release", err) {
			return r.fail(o, err, "prepare")
		}
	}
	build, ok := usableBuild(snap.builds)
	if !ok {
		o.status = "no usable build, see the comment"
		o.alert = newAlert(r.owner, "build-invalid:"+r.version+":"+snap.builds[0].Number,
			fmt.Sprintf("Apple has no usable build of %s: the newest one has expired or is not valid. Upload a new build, then run AltStore PAL by hand; it holds until then.", r.version), true)
		return o
	}
	if target.BuildID != build.ID {
		err := r.asc.SetBuild(ctx, target.ID, build.ID)
		if err != nil && !r.dry("attach build "+build.Number+" to "+r.version, err) {
			return r.fail(o, err, "prepare")
		}
	}
	if err := r.setWhatsNew(ctx, target.ID, whatsNew); err != nil {
		return r.fail(o, err, "prepare")
	}
	if r.skipped {
		return r.dryStop(o)
	}
	read, err := r.asc.Version(ctx, target.ID)
	if err != nil {
		return r.fail(o, err, "readback")
	}
	if read.VersionString != r.version || read.BuildID != build.ID || read.ReviewType != reviewNotarization || read.ReleaseType != releaseManual {
		return r.halt(o, fmt.Errorf("%s did not read back as prepared", r.version), "error:readback",
			fmt.Sprintf("%s did not read back from App Store Connect as prepared (version, build, notarization and manual release). The pass holds; check the version there, then run AltStore PAL by hand.", r.version))
	}
	if !submit {
		o.status = "ready in App Store Connect, waiting for the submission"
		o.alert = newAlert(r.owner, "ready:"+r.version,
			fmt.Sprintf("%s is ready in [App Store Connect](https://appstoreconnect.apple.com) (Notarization, build %s). Submit it there, or set `PAL_AUTO_SUBMIT` to `true`.", r.version, build.Number), false)
		return o
	}
	return r.submitVersion(ctx, o, target.ID, snap.subs)
}

// setWhatsNew sets the text on every localization of a version. Apple refuses What's New on an app's first version,
// with a 409 or a 422, and the text is then left out.
func (r *reconciler) setWhatsNew(ctx context.Context, versionID, text string) error {
	locs, err := r.asc.Localizations(ctx, versionID)
	if err != nil {
		return err
	}
	for _, loc := range locs {
		if loc.WhatsNew == text {
			continue
		}
		err := r.asc.SetWhatsNew(ctx, loc.ID, text)
		if r.dry("set What's New ("+loc.Locale+")", err) {
			continue
		}
		if refusedWhatsNew(err) {
			r.log("What's New skipped: App Store Connect refuses it on an app's first version")
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// submitVersion sends the version to review. It reuses an open submission that is still ready and holds nothing else,
// and creates one otherwise. An open submission holding another item holds the pass instead.
func (r *reconciler) submitVersion(ctx context.Context, o outcome, versionID string, subs []asc.Submission) outcome {
	var open *asc.Submission
	for i := range subs {
		if holdsOther(subs[i], versionID) {
			o.status = "held, see the comment"
			o.alert = newAlert(r.owner, "error:submission",
				fmt.Sprintf("An open review submission in [App Store Connect](https://appstoreconnect.apple.com) holds an item other than %s, so %s isn't sent to review. Finish or remove that submission there, then run AltStore PAL by hand; it holds until then.", r.version, r.version), true)
			return o
		}
		if open == nil && subs[i].State == stReadyForReview {
			open = &subs[i]
		}
	}
	if open == nil {
		s, err := r.asc.CreateSubmission(ctx, r.app)
		if r.dry("create a review submission", err) {
			return r.dryStop(o)
		}
		if err != nil {
			return r.fail(o, err, "submit")
		}
		open = &s
	}
	if !slices.Contains(open.VersionIDs, versionID) {
		err := r.asc.AddVersion(ctx, open.ID, versionID)
		if err != nil && !r.dry("add "+r.version+" to the review submission", err) {
			return r.fail(o, err, "submit")
		}
	}
	err := r.asc.Submit(ctx, open.ID, versionID)
	if err != nil && !r.dry("submit "+r.version+" to review", err) {
		return r.fail(o, err, "submit")
	}
	o.ticks = append(o.ticks, checklist.BoxSubmit)
	o.status = "submitted to Apple, waiting for its review"
	return o
}

// publish handles an accepted version whose package exists: it attaches the package to the release, then dispatches
// the website. The website is dispatched only while its box is open, and the box is the record of that dispatch.
func (r *reconciler) publish(ctx context.Context, o outcome, pkg string) outcome {
	o.ticks = append(o.ticks, checklist.BoxSubmit)
	if r.dryRun {
		r.log("would: fetch package %s and attach it to %s", pkg, r.tag)
	} else if err := r.attach(ctx, pkg, r.tag); err != nil {
		return r.halt(o, err, "error:attach",
			fmt.Sprintf("%s was accepted, but its package could not be fetched and attached to the release. The workflow log has the script's output. The pass holds; run AltStore PAL by hand once it is fixed.", r.version))
	}
	o.ticks = append(o.ticks, checklist.BoxAttach)
	if !r.boxes[checklist.BoxWebsite] {
		err := r.gh.Dispatch(ctx, websiteWorkflow, "master")
		if err != nil && !r.dry("dispatch "+websiteWorkflow+" on master", err) {
			o.err = err
			return o
		}
		o.ticks = append(o.ticks, checklist.BoxWebsite)
	}
	o.published = true
	o.status = "published, the website is deploying"
	return o
}

// rejected is a version Apple turned down, or whose submission has an open message. The API has no text of Apple's, so
// the pass only waits for a resubmission.
func (r *reconciler) rejected(o outcome) outcome {
	o.status = "rejected by Apple, answer it in App Store Connect"
	o.alert = newAlert(r.owner, "rejected:"+r.version,
		fmt.Sprintf("App Store Connect rejected %s, or its submission has an open message. The API doesn't carry Apple's text, so read it in [App Store Connect](https://appstoreconnect.apple.com) and answer there (the [altstore-pal skill](%s#a-rejection) has the steps). This pass keeps watching and picks up a resubmission.", r.version, r.skill), false)
	return o
}

// blocker returns the older version that this one waits for: one in review, or one with a submission that has an
// open message. Apple's states decide, not the boxes.
func (r *reconciler) blocker(versions []asc.Version, subs []asc.Submission) *asc.Version {
	for i := range versions {
		v := &versions[i]
		if !older(v.VersionString, r.version) {
			continue
		}
		if v.State == stWaiting || v.State == stInReview || inState(subs, v.ID, stUnresolved) {
			return v
		}
	}
	return nil
}

// renamable returns the newest older version that is still editable and in no submission. The pass gives it this
// version's number rather than creating one, and never to a lower number.
func (r *reconciler) renamable(versions []asc.Version, subs []asc.Submission) *asc.Version {
	var best *asc.Version
	for i := range versions {
		v := &versions[i]
		if !older(v.VersionString, r.version) || !editable(v.State) || inAnySubmission(subs, v.ID) {
			continue
		}
		if best == nil || older(best.VersionString, v.VersionString) {
			best = v
		}
	}
	return best
}

// fail records an App Store Connect error. A transient one only ends the pass, to be retried; a 401 or 403 needs the
// key's role fixed; anything else holds the pass.
func (r *reconciler) fail(o outcome, err error, step string) outcome {
	switch {
	case asc.IsTransient(err):
		o.err = err
		return o
	case asc.IsForbidden(err):
		return r.halt(o, err, "forbidden",
			fmt.Sprintf("App Store Connect refused the key: %s. Its role must be App Manager or Admin, and it must not be revoked. The pass holds; run AltStore PAL by hand once it is fixed. See the [altstore-pal skill](%s).", describe(err), r.skill))
	default:
		return r.halt(o, err, "error:"+step,
			fmt.Sprintf("%s stopped at the %s step: %s. The pass holds; run AltStore PAL by hand once it is fixed.", r.version, step, describe(err)))
	}
}

// halt records a step the pass can't do: the error is returned, the status says so, and one comment holds the pass.
func (r *reconciler) halt(o outcome, err error, key, text string) outcome {
	o.err = err
	o.status = "stopped, see the comment"
	o.alert = newAlert(r.owner, key, text, true)
	return o
}

// dry reports whether err is a write the dry run refused. The pass logs it and goes on, and the steps that would read
// it back are skipped.
func (r *reconciler) dry(what string, err error) bool {
	if !refused(err) {
		return false
	}
	r.log("would: %s", what)
	r.skipped = true
	return true
}

// dryStop ends a dry-run pass at a write whose result the steps after it would read back.
func (r *reconciler) dryStop(o outcome) outcome {
	r.log("dry run: stopped here, the steps after this one would read back what was refused")
	return o
}

// save writes one pass to the checklist in a single edit: the boxes, the status and the alert's key and hold. The
// alert's comment is posted only when its key is new, and after the edit that records the key, so a failed save posts
// nothing and a failed comment is never posted again. Once the release is published and no box is left, it closes.
func save(ctx context.Context, gh *checklist.GitHub, n int, o outcome, log logger) error {
	newKey, broken := false, false
	var final string
	err := gh.Edit(ctx, n, func(body string) string {
		_, st, ok := checklist.Parse(body)
		if !ok {
			broken = true
			final = body
			return body
		}
		b := body
		for _, box := range o.ticks {
			b = checklist.Tick(b, box)
		}
		if o.status != "" {
			b = checklist.SetStatus(b, o.status)
		}
		if o.alert != nil {
			if !slices.Contains(st.Notified, o.alert.key) {
				st.Notified = append(st.Notified, o.alert.key)
				newKey = true
			}
			if o.alert.hold {
				st.Hold = o.alert.key
			}
		}
		final = checklist.SetState(b, st)
		return final
	})
	if refused(err) {
		log("would: save the checklist")
	} else if err != nil {
		return err
	}
	if broken {
		return errors.New("the AltStore PAL section can't be read any more, so nothing was saved")
	}
	if newKey {
		err := gh.Comment(ctx, n, o.alert.text)
		if refused(err) {
			log("would: comment %s", o.alert.key)
		} else if err != nil {
			return err
		}
	}
	if o.published && checklist.AllTicked(final) {
		err := gh.Close(ctx, n, "")
		if refused(err) {
			log("would: close the checklist")
		} else if err != nil {
			return err
		}
	}
	return nil
}

// refused reports whether err is a write that a dry run refused.
func refused(err error) bool {
	return errors.Is(err, asc.ErrDryRun) || errors.Is(err, checklist.ErrDryRun)
}

// refusedWhatsNew reports Apple's refusal of What's New on an app's first version.
func refusedWhatsNew(err error) bool {
	var apiErr *asc.Error
	return errors.As(err, &apiErr) && (apiErr.Status == 409 || apiErr.Status == 422)
}

// describe says what failed, for a comment: Apple's error codes and details, never the reply itself.
func describe(err error) string {
	var apiErr *asc.Error
	switch {
	case errors.As(err, &apiErr):
		text := fmt.Sprintf("App Store Connect replied HTTP %d", apiErr.Status)
		if len(apiErr.Codes) > 0 {
			text += " (" + strings.Join(apiErr.Codes, ", ") + ")"
		}
		if len(apiErr.Details) > 0 {
			text += ": " + strings.Join(apiErr.Details, "; ")
		}
		return text
	case errors.Is(err, asc.ErrNotNotarization):
		return "the version is not a notarization, so it isn't sent to review"
	case errors.Is(err, asc.ErrNotSole):
		return "the submission holds other items, so it isn't sent to review"
	default:
		return "the request failed, see the workflow log"
	}
}

// findVersion returns the version with the version string, or nil.
func findVersion(versions []asc.Version, versionString string) *asc.Version {
	for i := range versions {
		if versions[i].VersionString == versionString {
			return &versions[i]
		}
	}
	return nil
}

// usableBuild returns the newest build that is valid and not expired. builds come newest first.
func usableBuild(builds []asc.Build) (asc.Build, bool) {
	for _, b := range builds {
		if b.ProcessingState == buildValid && !b.Expired {
			return b, true
		}
	}
	return asc.Build{}, false
}

// editable reports whether a version can still be changed, and is not with Apple.
func editable(state string) bool {
	switch state {
	case stPrepare, stReadyForReview, stDeveloperRejected, stRejected, stMetadataRejected, stInvalidBinary:
		return true
	}
	return false
}

// holdsOther reports whether a submission holds an item that is not versionID.
func holdsOther(s asc.Submission, versionID string) bool {
	if s.OtherItems > 0 {
		return true
	}
	for _, id := range s.VersionIDs {
		if id != versionID {
			return true
		}
	}
	return false
}

// inState reports whether a submission in state holds the version.
func inState(subs []asc.Submission, versionID, state string) bool {
	for _, s := range subs {
		if s.State == state && slices.Contains(s.VersionIDs, versionID) {
			return true
		}
	}
	return false
}

// inAnySubmission reports whether an open submission holds the version.
func inAnySubmission(subs []asc.Submission, versionID string) bool {
	for _, s := range subs {
		if slices.Contains(s.VersionIDs, versionID) {
			return true
		}
	}
	return false
}

// older reports whether version string a is lower than b, comparing the numbers between the dots.
func older(a, b string) bool {
	x, okA := numbers(a)
	y, okB := numbers(b)
	if !okA || !okB {
		return false
	}
	for i := range max(len(x), len(y)) {
		if xi, yi := at(x, i), at(y, i); xi != yi {
			return xi < yi
		}
	}
	return false
}

func numbers(v string) ([]int, bool) {
	var out []int
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func at(s []int, i int) int {
	if i < len(s) {
		return s[i]
	}
	return 0
}
