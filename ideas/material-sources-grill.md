# Material sources: grill

- status: approved (versions first)
- date: 2026-11-20
- brief: how things that are not quite an uploaded PDF (a course web page now; a photo of a sheet, and others later) become materials uniformly, with no one-off code or UI; judged from the tired student, who just wants "the homework page" in PSet and found like everything else
- sources: internal/material (service.go, steps.go, http.go), internal/work/read.go, internal/homework (assignment.go, find.go, worksheet.go), internal/store/schema.go, ideas/dependencies-grill.md (D8 to D11), ideas/backend-courses.md (5a decisions)

## Summary

### In one line

Where a material came from is an adapter behind one small Go interface: it brings the material in as pages (each with text and a picture), and may check it again. Past the adapter there is one kind of material, so the import, viewer, search, finds, figures, Undo and the purge never ask where a material came from. Two adapters for now: an upload (PDF) and a web page (a PDF PSet writes from the page's text). Both can be refreshed through one path.

### Decisions

| #      | Decision                                                                                                                                                                                                                                                                                                                                                                                                                                                | Why                                                                                                                                                     | Beat                                                                                                    |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| D1     | **One narrow `Source` interface.** Each origin brings a material in by producing its file, a PDF whose pages each have text and a picture, and may offer a refresh. Everything after the adapter is unchanged and origin-blind                                                                                                                                                                                                                          | A new origin is one file; finds, figures and the viewer never branch                                                                                    | A wide interface (each origin shows, reads, finds and crops itself); a bare origin column with switches |
| D2     | **Origins now: an uploaded PDF and a web page.** Photos and Word/Google Docs come later, as adapters                                                                                                                                                                                                                                                                                                                                                    | What 5a needs; photos were asked and dropped ("no photos for now")                                                                                      | Web and photo; web, photo and docs                                                                      |
| D3     | **A web page becomes a text PDF PSet writes:** fetched with a 20 s timeout, turned into text the old way (each table row on one line, cells split by " \| "), written with go-pdf/fpdf and an embedded UTF-8 font. Its address is kept on the material                                                                                                                                                                                                  | Pure Go, no new dependency; the Reader reads text anyway                                                                                                | Printing with headless Chrome                                                                           |
| D4     | **One material per address per course.** Adding the same address again reuses it and refreshes it                                                                                                                                                                                                                                                                                                                                                       | No duplicates; a set keeps one sheet                                                                                                                    | A new material each time                                                                                |
| ~~D5~~ | ~~**Refresh only when the student asks.** "Check again" refetches a web page, and "Upload a new version" replaces an upload's file. Both go through one undoable action: the file is replaced, the import runs again, and the review compares the new rows with the assignments made from it (added, changed, gone)~~ Reopened by D7                                                                                                                    |                                                                                                                                                         |                                                                                                         |
| D6     | **The frontend stays generic.** A material says its `origin` (and `url` for a web page) and which refresh it offers; the screens show one viewer and offer the action named                                                                                                                                                                                                                                                                             | The frontend's "abstract thing" is reading two fields, not a viewer per origin                                                                          | A viewer per origin                                                                                     |
| D7     | **A material is the stable thing; each fetch or upload is an immutable version.** A version has its own file, pages, sections, embeddings and detected numbering; `materials.version_id` points at the current one. Finds point at a version's page. Only when the student asks, "Check again" and "Upload a new version" add a version and move the pointer (undoable), then the read reviews it; a version a find refers to is kept (dependencies D4) | "Redo problem 4 from last week's sheet": the sheet shows the correction, last week's guide keeps the diagram it explains. A mutable file cannot do both | Replacing the file and keeping the old one only for Undo (D5)                                           |
| D8     | **How it arrives is separate from what it is.** An upload or a URL brings bytes; the format (PDF, HTML) picks the importer. A URL that returns a PDF goes through the PDF importer                                                                                                                                                                                                                                                                      | No web-only path for a professor's PDF link                                                                                                             | One adapter per origin doing both                                                                       |
| D9     | **A check that finds nothing usable changes nothing.** An empty page, a sign-in page or a refused fetch fails the check and leaves the current version                                                                                                                                                                                                                                                                                                  | Never a confident "every assignment is gone"                                                                                                            | Importing whatever came back                                                                            |
| D10    | **The review compares against what each set last accepted from its sheet**, not the set as it is now. A due date the student changed is not offered back unless the professor changed it too                                                                                                                                                                                                                                                            | The student's edits survive a check (a bug in #119's review)                                                                                            | Comparing with the set's current state                                                                  |
| D11    | **HTML keeps its table structure**: rowspan and colspan expanded, each cell with its column's header, written out as rows ("Date: Nov 3 \| Homework: 2.1 #4")                                                                                                                                                                                                                                                                                           | Due dates in semester tables come out right                                                                                                             | Plain text with cells split by " \| "                                                                   |

### The artifact

```go
// A Source is where a material comes from. It produces the material's file;
// past it, every material is the same.
type Source interface {
	Origin() string                                    // "upload" or "web"
	Fetch(ctx context.Context, dst string) (Got, error) // write the PDF at dst; Got holds the title, hash and url
	Refresh() bool                                      // whether it can be checked again with no new input
}
```

Wire: `Material.origin` ("upload" | "web"), `Material.url` (web only). Schema: `materials.origin`, `materials.url`. A material's address is unique per course among materials that are not removed.

Actions:

- `read.start {courseId, uploadId | url, setId?}`
- `material.add {courseId, uploadId | url}`
- `material.refresh {id, uploadId?}`: no `uploadId` means refetch a web page; with one, it is the upload's new version. Undoable: the old file is kept until the purge, so Undo restores it exactly (dependencies D5, D6).

### Assumed

- A1 A refresh that changes nothing (same hash) says "No changes." and changes nothing, spending no model call.
- A2 A page that needs a sign-in, or that comes back empty, fails with a fix: "Save the page as PDF and upload it."
- A3 Two addresses are the same once the `#fragment` and a trailing slash are dropped.
- A4 A web material can be a textbook if detection finds numbered problems, like any material (dependencies D9).
- A5 A refresh re-runs all five import steps (contents, numbering and search included); a course page costs a fraction of a cent.
- A6 The font is a free UTF-8 font (DejaVu Sans, about 300 KB in the binary).

### Not now (from the outside review, 2026-12-02)

Separate blob and source tables, content-addressed storage, text-quote anchors and "find in latest version", HTTP validators and Retry-After, semantic change hashes, step cache-hit accounting, a laid-out HTML study view with images and math, Word, Google Drive and photos. Each can come later without changing D7 to D11.

### Open

- Build order: versions first (pages, sections and embeddings under a version; finds point at a version; "Upload a new version"), before track 5b writes any find. Then web pages on the same machinery.

- Photos of sheets (one material per batch of photos, read like a scan) are next when wanted: one more adapter.
- Track 8 shows `origin`, `url` and the refresh action; I tell its session once this is approved.

## Reversals

- **The wire, as built** (2026-12-25): `material.refresh {id, uploadId?}` is two
  actions, since they are two buttons with their own words: `material.version {id,
  uploadId}` (built with D7) and `material.check {id}`. A sheet has `read.check
  {sheetId, uploadId?, setId?}`, which adds the version and its review in one write,
  so one Undo takes both back.
- **The `Source` interface** (D1) is a function that brings a file in
  (`material.Bring`), from an upload or an address: with D8's split there is nothing
  else for each origin to answer.

## Disagreements

## Frontier

## Log

### Batch 0 (before the grill)

- Q: Web pages as materials: how should PSet keep that page? Options: PDF of its text (Recommended) / Text-only material / Print with headless Chrome.
- A: "So we are running into issues again. Trying to fit something thats not quite a material into it. Should we have sub material types? How can we make this fit in, while keeping it uniform and avoiding one-off code + ui? I want to solve this now"
- Q: Same web address added again in a course? Options: Reuse and refresh (Recommended) / A new material each time.
- A: "Reuse and refresh (Recommended)"

### Gate 0

Audit shown (every material a PDF; five import steps; everything downstream works on pages with text and a picture; roles textbook, material, sheet; D10 makes sheets findable, so they need pictures). Jack: "facts look right, ask the questions. What about designing in some sort of abstract way so each material depending on its origin has different methods to show it, pull information from it, update it (if thats avalible) etc. Then the front can also do the abstract thing. Or maybe Im just fucking stupid I dont even know"

### Batch 1

- Q1 Where the per-origin abstraction sits. Narrow: adapter feeds pages (Recommended) / Wide: adapter shows and reads too / Just an origin field. A: "Narrow: adapter feeds pages (Recommended)"
- Q2 Origins now. Web page and photo (Recommended) / Web page only / Web, photo and Word/Google Docs. A: "Web page and photo (Recommended)"
- Q3 How a changed web page is noticed. Student presses Check again (Recommended) / Check daily, flag changes. A: "Student presses Check again (Recommended)"

### Batch 2

- Q4 How the web adapter turns a page into pages. Text PDF, PSet-written (Recommended) / Headless Chrome print. A: "Text PDF, PSet-written (Recommended)"
- Q5 Should an uploaded sheet get the same refresh path. Yes: Upload a new version (Recommended) / No: only web pages refresh. A: "Yes: Upload a new version (Recommended)"
- Q6 Two photos of a two-page sheet. One material, a page each (Recommended) / One material per photo. A: "no photos for now, just pdf and website." (reopens Q2: origins now are the upload and the web page)

### Batch 3 (an outside review, 2026-12-02)

Jack pasted a review from another model arguing for immutable snapshots, an acquirer/importer split, three-way review, header-aware HTML and much more, and asked what to take. Recommended: versions (D7), arrival vs format (D8), no confident "all gone" (D9), review against what was accepted (D10), table headers (D11); skip the rest for now. A: "yes, versions first, then ask the two questions"
