package archive

import (
	"testing"
)

const sampleSearchPage = `
<html>
  <body>
    <a href="/bands/Metallica/125">Metallica</a>
    <a href="https://www.metal-archives.com/bands/Metallika/126">Metallika</a>
    <a href="/artists/Someone/999">Someone</a>
  </body>
</html>`

const sampleAjaxSearchResponse = `{
	"error": "",
	"iTotalRecords": 2,
	"iTotalDisplayRecords": 2,
	"sEcho": 0,
	"aaData": [
		["<a href=\"https://www.metal-archives.com/bands/Nightwish/39\">Nightwish</a>", "Symphonic Metal", "Finland"],
		["<a href=\"/bands/Avatar/3540251325\">Avatar</a>", "Melodic Death Metal", "Sweden"]
	]
}`

const sampleDiscographyPage = `
<table class="display discog">
	<tbody>
		<tr>
			<td><a href="https://www.metal-archives.com/albums/Test/Band_One/1">Band One</a></td>
			<td class="album">Full-length</td>
			<td class="album">2012</td>
			<td>&nbsp;</td>
		</tr>
		<tr>
			<td><a href="https://www.metal-archives.com/albums/Test/Band_Two/2">Band Two</a></td>
			<td class="single">Single</td>
			<td class="single">2024</td>
			<td>&nbsp;</td>
		</tr>
	</tbody>
</table>`

const sampleBandInfoPage = `
<div id="band_stats">
	<dl class="float_left">
		<dt>Country of origin:</dt>
		<dd><a href="/lists/FI">Finland</a></dd>
		<dt>Status:</dt>
		<dd class="active">Active</dd>
	</dl>
</div>
<div id="band_tab_members_current">
	<div class="ui-tabs-panel-content">
		<table class="display lineupTable" cellpadding="0" cellspacing="0">
			<tr class="lineupRow">
				<td width="200" valign="top"><a href="/artists/A/1" class="bold">Member A</a></td>
				<td>Vocals&nbsp;(2010-present)</td>
			</tr>
			<tr class="lineupRow">
				<td width="200" valign="top"><a href="/artists/B/2" class="bold">Member B</a></td>
				<td>Guitars&nbsp;(2012-present)</td>
			</tr>
		</table>
	</div>
</div>`

// TestParseCandidates verifies that only valid band links are extracted.
func TestParseCandidates(t *testing.T) {
	t.Parallel()

	results := parseCandidates(sampleSearchPage, "https://www.metal-archives.com")
	if len(results) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(results))
	}

	if results[0].ID == results[1].ID {
		t.Fatalf("expected unique IDs, got duplicated value %q", results[0].ID)
	}
}

// TestNameFromPath verifies that path-based names are decoded correctly.
func TestNameFromPath(t *testing.T) {
	t.Parallel()

	name := nameFromPath("/bands/Khold_%2528NO%2529/4242")
	if name == "" {
		t.Fatalf("expected decoded name, got empty string")
	}
}

// TestParseAjaxCandidates verifies extraction from the JSON payload used by search AJAX.
func TestParseAjaxCandidates(t *testing.T) {
	t.Parallel()

	results, err := parseAjaxCandidates(
		[]byte(sampleAjaxSearchResponse),
		"https://www.metal-archives.com",
	)
	if err != nil {
		t.Fatalf("unexpected error parsing ajax payload: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(results))
	}

	if results[0].ID == "" || results[1].ID == "" {
		t.Fatalf("expected candidate IDs to be populated")
	}
}

// TestParseDiscographyRows verifies release extraction and latest selection.
func TestParseDiscographyRows(t *testing.T) {
	t.Parallel()

	releases := parseDiscographyRows(sampleDiscographyPage)
	if len(releases) != 2 {
		t.Fatalf("expected 2 releases, got %d", len(releases))
	}

	latest := newestRelease(releases)
	if latest.AlbumName != "Band Two" {
		t.Fatalf("expected latest album Band Two, got %q", latest.AlbumName)
	}

	if latest.Year != "2024" {
		t.Fatalf("expected latest year 2024, got %q", latest.Year)
	}
}

// TestParseBandMetadataField verifies extraction of metadata labels from band page HTML.
func TestParseBandMetadataField(t *testing.T) {
	t.Parallel()

	country := parseBandMetadataField(sampleBandInfoPage, "Country of origin:")
	if country != "Finland" {
		t.Fatalf("expected country Finland, got %q", country)
	}

	status := parseBandMetadataField(sampleBandInfoPage, "Status:")
	if status != "Active" {
		t.Fatalf("expected status Active, got %q", status)
	}
}

// TestParseCurrentLineupRows verifies current lineup extraction from band page HTML.
func TestParseCurrentLineupRows(t *testing.T) {
	t.Parallel()

	lineup := parseCurrentLineupRows(sampleBandInfoPage)
	if len(lineup) != 2 {
		t.Fatalf("expected 2 lineup members, got %d", len(lineup))
	}

	if lineup[0].Name != "Member A" || lineup[0].Roles != "Vocals (2010-present)" {
		t.Fatalf("unexpected first lineup member: %#v", lineup[0])
	}
}
