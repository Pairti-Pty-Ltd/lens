#!/usr/bin/env bash
# Write the demo library the website recordings are made from: a Git working
# tree with harbour-survey/ and team-handbook/, and a .pairti-reports.json at
# its root with two reports. Every word is written for the page; no client
# document is in it.
# Usage: scripts/website-fixture.sh [dir]   prints the directory it wrote.
set -euo pipefail
dir="${1:-$(mktemp -d "${TMPDIR:-/tmp}/lens-fixture.XXXXXX")}"
mkdir -p "$dir"
cd "$dir"
rm -rf harbour-survey team-handbook .pairti-reports.json .git
mkdir -p harbour-survey team-handbook

cat > harbour-survey/01-overview.md <<'EOF'
# Harbour survey

Field notes from the eastern breakwater, written up for the council report.

## Scope

The survey covers the inner basin, the fuel jetty, and the two public ramps. Each site was visited at low water on three mornings in October.
EOF

cat > harbour-survey/02-methods.md <<'EOF'
# Methods

Each site was walked at low water with a tape, a level, and a camera. Depths were read from the tide gauge at the fuel jetty and corrected to chart datum.

## Photographs

Every photograph was taken from a marked point so the next survey can repeat it.
EOF

cat > harbour-survey/03-findings.md <<'EOF'
# Findings

- The fuel jetty piles show surface rust above the tide line.
- Ramp two has a 40 mm step at the toe that catches trailers.
- The basin signage is legible from the water but not from the car park.

| Site | Condition | Priority |
| --- | --- | --- |
| Fuel jetty | Fair | Medium |
| Ramp one | Good | Low |
| Ramp two | Poor | High |
| Signage | Fair | Medium |
EOF

cat > harbour-survey/04-sediment-and-dredging-recommendations.md <<'EOF'
# Sediment and dredging

Silt has built up along the inside of the breakwater since the last dredge. At low water the channel to ramp two is under a metre deep.

## Recommendations

Repair the ramp toe before winter, as the first job. Dredge the ramp two channel in the autumn window, when the basin is quiet.
EOF

cat > team-handbook/field-safety.md <<'EOF'
# Field safety

Work in pairs on the water's edge. Check the tide table before you leave and tell the office when you expect to be back.

## On the breakwater

Wear a life jacket beyond the rail. Stay off the rocks when they are wet.
EOF

cat > team-handbook/onboarding.md <<'EOF'
# Onboarding

Your first week is spent with the survey team. Read the field safety note before your first site visit.
EOF

cat > team-handbook/reviews.md <<'EOF'
# Reviews

Every report is read by a second person before it goes to the client. The reviewer checks the figures against the field notes.
EOF

cat > .pairti-reports.json <<'EOF'
{
  "open": "report-1",
  "reports": [
    {
      "id": "report-1",
      "name": "Harbour survey",
      "template": "pairti",
      "files": [
        "harbour-survey/01-overview.md",
        "harbour-survey/02-methods.md",
        "harbour-survey/03-findings.md",
        "harbour-survey/04-sediment-and-dredging-recommendations.md"
      ]
    },
    {
      "id": "report-2",
      "name": "New starter pack",
      "template": "pairti",
      "files": [
        "team-handbook/onboarding.md",
        "team-handbook/reviews.md"
      ]
    }
  ]
}
EOF

export GIT_AUTHOR_NAME="Survey team" GIT_AUTHOR_EMAIL="survey@example.com"
export GIT_COMMITTER_NAME="Survey team" GIT_COMMITTER_EMAIL="survey@example.com"
git init -q -b main
git add harbour-survey team-handbook
GIT_AUTHOR_DATE="2026-10-14T09:00:00+11:00" GIT_COMMITTER_DATE="2026-10-14T09:00:00+11:00" \
  git commit -q -m "Write up the harbour survey and the team handbook."
git add .pairti-reports.json
GIT_AUTHOR_DATE="2026-10-15T10:30:00+11:00" GIT_COMMITTER_DATE="2026-10-15T10:30:00+11:00" \
  git commit -q -m "Add the Harbour survey report."
echo "$dir"
