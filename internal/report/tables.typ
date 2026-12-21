// A path or compound token can break after a slash, underscore, dot or hyphen.
// The break is invisible. Without it one file path sets the column wider than
// the page and the rest of the row is drawn off the edge.
#let lens-soft(body) = {
  show regex("[/_.\\-]"): it => [#it#sym.zws]
  body
}

// Measure the styled cells, including the template's padding. Breaking at
// whitespace gives the minimum width that preserves every word in a column.
#let lens-widths(t) = range(t.rows.first().len()).map(x => {
  let col = lens-soft(table(columns: 1, ..t.rows.map(row => row.at(x))))
  let minimum = measure({ show regex("\\s+"): linebreak(); col }).width
  (min: minimum, ideal: calc.max(minimum, measure(col).width))
})

#let lens-body(t, columns) = lens-soft({
  set table.cell(breakable: false)
  if t.caption != [] { block(sticky: true, t.caption) }
  let cells = if t.header {
    (table.header(..t.rows.first()),) + t.rows.slice(1).flatten()
  } else { t.rows.flatten() }
  table(columns: columns, ..cells)
})

#let lens-candidate(t, widths, available, height, remaining) = {
  let minimum = widths.map(c => c.min).sum()
  let ideal = widths.map(c => c.ideal).sum()
  let fraction = if ideal <= minimum { 0 } else {
    calc.clamp((available - minimum) / (ideal - minimum), 0, 1)
  }
  let raw = widths.map(c => c.min + fraction * (c.ideal - c.min))
  let total = raw.sum()
  // Draw inside the content box. Ranking still sees the unscaled minimum, so
  // a table that would be squeezed in portrait can move to landscape.
  let columns = if total > available { raw.map(c => c * (available / total)) } else { raw }
  let body = lens-body(t, columns)
  let header = if t.header { (table.header(..t.rows.first()),) } else { () }
  let data = if t.header { t.rows.slice(1) } else { t.rows }
  let used = measure(body, width: available).height
  let pages = 1
  let splits = 0
  let spare = remaining - used
  if spare < 0pt {
    // Replay row boundaries at the chosen column widths. Reserve the
    // repeated header on each continuation, and the caption only once.
    let row-height(row) = measure(table(columns: columns, ..row), width: available).height
    let head = if t.header { row-height(header) } else { 0pt }
    let caption = if t.caption == [] { 0pt } else {
      used - measure(table(columns: columns, ..header, ..data.flatten()), width: available).height
    }
    spare = remaining - head - caption
    for (i, row) in data.enumerate() {
      let h = row-height(row)
      if h > spare and (i > 0 or remaining < height) {
        pages += 1
        if i > 0 { splits += 1 }
        spare = height - head - (if i == 0 { caption } else { 0pt })
      }
      spare -= h
    }
  }
  (body: body, overflow: calc.max(0pt, minimum - available), pages: pages,
   splits: splits, spare: spare)
}

// Auto margins in Typst are 2.5 / 21 of the shorter paper dimension.
#let lens-area(w, h) = {
  let margin(side, extent) = {
    let m = page.margin
    if type(m) == dictionary {
      let fallback = if side == "left" { m.at("inside", default: auto) }
        else if side == "right" { m.at("outside", default: auto) } else { auto }
      m = m.at(side, default: fallback)
    }
    if m == auto { calc.min(w, h) * 2.5 / 21 } else { m.length + m.ratio * extent }
  }
  (w: w - margin("left", w) - margin("right", w),
   h: h - margin("top", h) - margin("bottom", h), bottom: h - margin("bottom", h))
}

#let lens-tables(tables, following: false) = {
  // The decision itself can move to the next page. Anchor the measurement
  // independently, at the end of the preceding flow, to avoid oscillation.
  let anchor = label("lens-table-start-" + str(tables.first().id))
  [#metadata(none)#anchor]
  context {
    // Respect landscape and unbounded paper supplied by a project template.
    if page.flipped or type(page.width) != length or type(page.height) != length or page.width >= page.height {
      for t in tables { lens-body(t, t.rows.first().len()) }
      return
    }
    let p = lens-area(page.width, page.height)
    let l = lens-area(page.height, page.width)
    let remaining = calc.min(p.h, calc.max(0pt, p.bottom - query(anchor).last().location().position().y))
    let land-left = l.h
    let wide = ()
    for (i, t) in tables.enumerate() {
      let widths = lens-widths(t)
      let portrait = lens-candidate(t, widths, p.w, p.h, remaining)
      let land = lens-candidate(t, widths, l.w, l.h, land-left)
      // Prefer printable words, then fewer divisions of a table, then fewer
      // pages including transitions. An equal score stays in portrait.
      let rotate = if land.overflow != portrait.overflow { land.overflow < portrait.overflow }
        else if land.splits != portrait.splits { land.splits < portrait.splits }
        else {
          let enter = int(remaining < p.h and wide.len() == 0)
          let leave = int(following or i + 1 < tables.len())
          let land-pages = land.pages + enter + leave
          if land-pages != portrait.pages { land-pages < portrait.pages }
          else { portrait.pages > 1 and land.spare / l.h < portrait.spare / p.h }
        }
      if rotate {
        wide.push(land.body)
        land-left = calc.max(0pt, land.spare)
        remaining = p.h
      } else {
        if wide.len() > 0 { page(flipped: true, wide.join()); wide = () }
        portrait.body
        if i + 1 < tables.len() { lens-tables(tables.slice(i + 1), following: following) }
        break
      }
    }
    if wide.len() > 0 { page(flipped: true, wide.join()) }
  }
}
