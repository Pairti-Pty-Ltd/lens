local active = {
  prefix = os.getenv("LENS_STYLE_PREFIX"),
  logo_mm = os.getenv("LENS_LOGO_WIDTH"),
  logo_alt = os.getenv("LENS_LOGO_ALT"),
  font = os.getenv("LENS_BODY_FONT"),
  header_color = os.getenv("LENS_TABLE_INK"),
}

local function stringify(value, fallback)
  if value == nil then
    return fallback or ""
  end
  local text = pandoc.utils.stringify(value)
  if text == "" then
    return fallback or ""
  end
  return text
end

local function styled_para(text, style)
  return pandoc.Div({ pandoc.Para({ pandoc.Str(text) }) }, { ["custom-style"] = style })
end

local function cover_logo()
  return pandoc.Div({
    pandoc.Para({
      pandoc.Image({ pandoc.Str(active.logo_alt) }, "logo.png", "", { width = active.logo_mm })
    })
  }, { ["custom-style"] = active.prefix .. "CoverBrand" })
end

local function page_break()
  return pandoc.RawBlock("openxml", '<w:p><w:r><w:br w:type="page"/></w:r></w:p>')
end

local function toc_field()
  return pandoc.RawBlock("openxml", [[
<w:p>
  <w:pPr><w:pStyle w:val="]] .. active.prefix .. [[TOCTitle"/></w:pPr>
  <w:r><w:t>Contents</w:t></w:r>
</w:p>
<w:p>
  <w:r><w:fldChar w:fldCharType="begin" w:dirty="true"/></w:r>
  <w:r><w:instrText xml:space="preserve">TOC \o "1-2" \h \z \u</w:instrText></w:r>
  <w:r><w:fldChar w:fldCharType="separate"/></w:r>
  <w:r><w:t>Right-click and update field to refresh the table of contents.</w:t></w:r>
  <w:r><w:fldChar w:fldCharType="end"/></w:r>
</w:p>
]])
end


local function xml_escape(value)
  return tostring(value)
    :gsub("&", "&amp;")
    :gsub("<", "&lt;")
    :gsub(">", "&gt;")
    :gsub('"', "&quot;")
end

local function text_run(text, opts)
  opts = opts or {}
  local escaped = xml_escape(text)
  local space = ""
  if escaped:match("^%s") or escaped:match("%s$") then
    space = ' xml:space="preserve"'
  end

  local rpr = ""
  if opts.color or opts.bold or opts.marked or opts.link then
    rpr = '<w:rPr>'
    if opts.link then
      rpr = rpr .. '<w:rStyle w:val="Hyperlink" />'
    end
    rpr = rpr .. '<w:rFonts w:ascii="' .. xml_escape(active.font) .. '" w:hAnsi="' .. xml_escape(active.font) .. '" w:cs="' .. xml_escape(active.font) .. '" />'
    if opts.bold then
      rpr = rpr .. '<w:b /><w:bCs />'
    end
    if opts.color then
      rpr = rpr .. '<w:color w:val="' .. opts.color .. '" />'
    end
    if opts.marked then
      rpr = rpr .. '<w:highlight w:val="yellow" />'
    end
    rpr = rpr .. '</w:rPr>'
  end

  return "<w:r>" .. rpr .. "<w:t" .. space .. ">" .. escaped .. "</w:t></w:r>"
end

-- Word field codes need the URL quoted; escape characters that would break the field.
local function field_url(url)
  return tostring(url):gsub('"', "%%22"):gsub("\\", "%%5C")
end

-- A clickable link inside the raw OpenXML table. Raw XML cannot add a
-- relationship for <w:hyperlink r:id>, so this uses a HYPERLINK field instead,
-- which Word and LibreOffice open as a normal hyperlink.
local function link_runs(run, target)
  local instr
  if target:sub(1, 1) == "#" then
    instr = ' HYPERLINK \\l "' .. field_url(target:sub(2)) .. '" '
  else
    instr = ' HYPERLINK "' .. field_url(target) .. '" '
  end
  return '<w:r><w:fldChar w:fldCharType="begin" /></w:r>'
    .. '<w:r><w:instrText xml:space="preserve">' .. xml_escape(instr) .. '</w:instrText></w:r>'
    .. '<w:r><w:fldChar w:fldCharType="separate" /></w:r>'
    .. run
    .. '<w:r><w:fldChar w:fldCharType="end" /></w:r>'
end

-- Keep inherited styles scoped to the children of each Pandoc inline.
local function inline_runs(inlines, opts)
  local parts, buffer = {}, {}
  local function flush()
    if #buffer > 0 then
      table.insert(parts, text_run(table.concat(buffer), opts))
      buffer = {}
    end
  end

  for _, inline in ipairs(inlines) do
    if inline.t == "LineBreak" then
      flush()
      table.insert(parts, "<w:r><w:br /></w:r>")
    elseif inline.t == "Space" or inline.t == "SoftBreak" then
      table.insert(buffer, " ")
    elseif inline.t ~= "Note" and inline.content ~= nil and type(inline.content) ~= "string" then
      flush()
      local child = {
        color = opts.color,
        bold = opts.bold or inline.t == "Strong",
        marked = opts.marked or (inline.t == "Span" and inline.classes:includes("mark")),
        link = opts.link or inline.t == "Link",
      }
      local runs = inline_runs(inline.content, child)
      if inline.t == "Link" then
        if runs == "" then runs = text_run(inline.target, child) end
        runs = link_runs(runs, inline.target)
      end
      table.insert(parts, runs)
    else
      table.insert(buffer, pandoc.utils.stringify(inline))
    end
  end
  flush()
  return table.concat(parts)
end

local function cell_runs(cell, opts)
  local inlines = pandoc.utils.blocks_to_inlines(cell.contents, {pandoc.Space()})
  return inline_runs(inlines, opts)
end

local function table_cell(cell, is_header)
  local tcpr = '<w:tcPr><w:tcVAlign w:val="top" />'
  if cell.col_span and cell.col_span > 1 then
    tcpr = tcpr .. '<w:gridSpan w:val="' .. tostring(cell.col_span) .. '" />'
  end
  tcpr = tcpr .. '</w:tcPr>'
  local opts = {}
  if is_header then
    opts = { color = active.header_color, bold = true }
  end
  return '<w:tc>' .. tcpr .. '<w:p><w:pPr><w:pStyle w:val="Compact" />' .. (is_header and '<w:keepNext />' or '') .. '</w:pPr>' .. cell_runs(cell, opts) .. '</w:p></w:tc>'
end

local function table_row(row, is_header)
  local tr = '<w:tr>'
  if is_header then
    tr = tr .. '<w:trPr><w:tblHeader w:val="true" /></w:trPr>'
  end
  for _, cell in ipairs(row.cells) do
    tr = tr .. table_cell(cell, is_header)
  end
  return tr .. '</w:tr>'
end

local function openxml_table(tbl)
  local xml = [[<w:tbl>
<w:tblPr>
  <w:tblStyle w:val="Table" />
  <w:tblW w:w="0" w:type="auto" />
  <w:tblLayout w:type="autofit" />
  <w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1" />
</w:tblPr>]]

  for _, row in ipairs(tbl.head.rows) do
    xml = xml .. table_row(row, true)
  end

  for _, body in ipairs(tbl.bodies) do
    for _, row in ipairs(body.head or {}) do
      xml = xml .. table_row(row, false)
    end
    for _, row in ipairs(body.body or {}) do
      xml = xml .. table_row(row, false)
    end
  end

  for _, row in ipairs(tbl.foot.rows) do
    xml = xml .. table_row(row, false)
  end

  return xml .. '</w:tbl>'
end

-- A4 content box from the export template: 22mm side margins, so the text
-- column is 166mm. A picture uses that width when it is wider, and at most
-- 230mm of height. It is not enlarged. A mermaid diagram (diag-N.png, or
-- pieces diag-N-M.png when it is too tall to stay readable on one page)
-- arrives with the width the PDF uses, so every piece of one diagram keeps
-- one scale. Without a width it uses the same box, measured at 192 dpi
-- because the PNG is drawn at scale 2.
local MAX_IMAGE_WIDTH_MM = 166
local MAX_IMAGE_HEIGHT_MM = 230
local DIAGRAM_WIDTH_MM = 166
local DIAGRAM_HEIGHT_MM = 230

local function read_bytes(path)
  if os.getenv("LENS_LIBRARY_SNAPSHOT") == "true" then
    local _, bytes = pandoc.mediabag.lookup(path)
    return bytes
  end
  local handle = io.open(path, "rb")
  if not handle then
    return nil
  end
  local data = handle:read("*a")
  handle:close()
  return data
end

local function be16(data, index)
  local hi, lo = data:byte(index, index + 1)
  return hi * 256 + lo
end

local function be32(data, index)
  local a, b, c, d = data:byte(index, index + 3)
  return ((a * 256 + b) * 256 + c) * 256 + d
end

local function image_pixels(path)
  local data = read_bytes(path)
  if not data then
    return nil
  end
  if data:sub(1, 8) == "\137PNG\r\n\26\n" and #data >= 24 then
    return be32(data, 17), be32(data, 21)
  end
  if data:sub(1, 2) ~= "\255\216" then
    return nil
  end
  local index = 3
  while index < #data - 8 do
    if data:byte(index) ~= 0xFF then
      return nil
    end
    local marker = data:byte(index + 1)
    if marker == 0xC0 or marker == 0xC1 or marker == 0xC2 then
      return be16(data, index + 7), be16(data, index + 5)
    end
    local length = be16(data, index + 2)
    if length < 2 then
      return nil
    end
    index = index + 2 + length
  end
  return nil
end

function Image(img)
  -- An author width, including width="320" on an HTML image, wins. A diagram
  -- piece also arrives with the width the PDF already chose.
  if img.attributes["width"] then
    return img
  end
  local width_px, height_px = image_pixels(img.src)
  local max_w, max_h, dpi = MAX_IMAGE_WIDTH_MM, MAX_IMAGE_HEIGHT_MM, 96
  if img.src:find("diag%-") then
    max_w, max_h, dpi = DIAGRAM_WIDTH_MM, DIAGRAM_HEIGHT_MM, 192
  end
  local width_mm = max_w
  if width_px and height_px and width_px > 0 and height_px > 0 then
    local natural_width = width_px / dpi * 25.4
    local natural_height = height_px / dpi * 25.4
    local scale = math.min(1, max_w / natural_width, max_h / natural_height)
    width_mm = natural_width * scale
  end
  img.attributes["width"] = string.format("%.1fmm", width_mm)
  img.attributes["height"] = nil
  return img
end

local function inlines_have_image(inlines)
  for _, inline in ipairs(inlines) do
    if inline.t == "Image" then
      return true
    end
  end
  return false
end

local function blocks_have_image(blocks)
  for _, block in ipairs(blocks) do
    if (block.t == "Para" or block.t == "Plain" or block.t == "Header") and inlines_have_image(block.content) then
      return true
    end
  end
  return false
end

local function rows_have_image(rows)
  for _, row in ipairs(rows or {}) do
    for _, cell in ipairs(row.cells) do
      if blocks_have_image(cell.contents) then
        return true
      end
    end
  end
  return false
end

-- Cell margins are about 2mm a side. Keep a picture inside that box.
local CELL_PAD_MM = 6

local function length_mm(value)
  if type(value) ~= "string" or value == "" then
    return nil
  end
  local n = tonumber(value:match("^([%d%.]+)"))
  if not n then
    return nil
  end
  if value:find("px$") or value:match("^[%d%.]+$") then
    return n / 96 * 25.4
  end
  if value:find("cm$") then
    return n * 10
  end
  if value:find("in$") then
    return n * 25.4
  end
  if value:find("%%$") then
    return n / 100 * MAX_IMAGE_WIDTH_MM
  end
  return n
end

local function column_count(tbl)
  local n = tbl.colspecs and #tbl.colspecs or 0
  if n > 0 then
    return n
  end
  local function from(rows)
    for _, row in ipairs(rows or {}) do
      if row.cells and #row.cells > 0 then
        return #row.cells
      end
    end
    return 0
  end
  n = from(tbl.head and tbl.head.rows)
  if n > 0 then
    return n
  end
  for _, body in ipairs(tbl.bodies or {}) do
    n = from(body.body)
    if n > 0 then
      return n
    end
  end
  return 1
end

local function column_fraction(tbl, index)
  local spec = tbl.colspecs and tbl.colspecs[index]
  if type(spec) ~= "table" then
    return 0
  end
  local width = spec[2] or spec.width
  if type(width) ~= "number" or width <= 0 then
    return 0
  end
  return width
end

-- The share of the text column this cell is laid out in, minus the margin
-- Word keeps inside the border.
local function cell_width_mm(tbl, index)
  local n = column_count(tbl)
  local frac = column_fraction(tbl, index)
  local share = MAX_IMAGE_WIDTH_MM / n
  if frac > 0 then
    share = MAX_IMAGE_WIDTH_MM * frac
  end
  local room = share - CELL_PAD_MM
  if room < share * 0.75 then
    room = share * 0.75
  end
  return room
end

local function fit_cell_image(img, cell_mm)
  local width_px, height_px = image_pixels(img.src)
  local dpi = 96
  if img.src:find("diag%-") then
    dpi = 192
  end
  local want = cell_mm
  if width_px and height_px and width_px > 0 and height_px > 0 then
    local natural_w = width_px / dpi * 25.4
    local natural_h = height_px / dpi * 25.4
    local scale = math.min(1, cell_mm / natural_w, MAX_IMAGE_HEIGHT_MM / natural_h)
    want = natural_w * scale
  end
  -- Image() may already have set the page-column width. A smaller length is
  -- the author's (an HTML width, or a picture that was not enlarged).
  local authored = length_mm(img.attributes["width"])
  if authored and authored > 0 and authored < MAX_IMAGE_WIDTH_MM - 0.2 then
    want = math.min(want, authored)
  end
  if want > cell_mm then
    want = cell_mm
  end
  img.attributes["width"] = string.format("%.1fmm", want)
  img.attributes["height"] = nil
  return img
end

local function fit_row_images(tbl, row)
  if not row then
    return
  end
  for index, cell in ipairs(row.cells) do
    local mm = cell_width_mm(tbl, index)
    local walked = pandoc.walk_block(pandoc.Div(cell.contents), {
      Image = function(img)
        return fit_cell_image(img, mm)
      end,
    })
    cell.contents = walked.content
  end
end

local function fit_rows_images(tbl, rows)
  for _, row in ipairs(rows or {}) do
    fit_row_images(tbl, row)
  end
end

local function fit_table_images(tbl)
  fit_rows_images(tbl, tbl.head and tbl.head.rows)
  fit_rows_images(tbl, tbl.foot and tbl.foot.rows)
  for _, body in ipairs(tbl.bodies or {}) do
    fit_rows_images(tbl, body.head)
    fit_rows_images(tbl, body.body)
  end
end

-- The OpenXML rebuild keeps header colour, and it can only emit text runs.
-- A table that contains a picture stays a Pandoc table so the picture is
-- embedded. The reference document still styles the header. Pictures are
-- scaled to the cell first: the page-column width is wider than the cell
-- and Word clips the overflow.
local function table_has_image(tbl)
  if rows_have_image(tbl.head.rows) or rows_have_image(tbl.foot.rows) then
    return true
  end
  for _, body in ipairs(tbl.bodies) do
    if rows_have_image(body.head) or rows_have_image(body.body) then
      return true
    end
  end
  return false
end

function Table(tbl)
  if table_has_image(tbl) then
    fit_table_images(tbl)
    return tbl
  end
  local blocks = {}
  if #tbl.caption.long > 0 then
    table.insert(blocks, pandoc.Div(tbl.caption.long, { ["custom-style"] = "Table Caption" }))
  end
  table.insert(blocks, pandoc.RawBlock("openxml", openxml_table(tbl)))
  return blocks
end

function HorizontalRule()
  return {}
end

function Pandoc(doc)
  local meta = doc.meta
  local title = stringify(meta.title, "Project Export")
  local subtitle = stringify(meta.subtitle)
  local author = stringify(meta.author)
  local date = stringify(meta.date, os.date("%Y-%m-%d"))
  local client = stringify(meta.client, "")
  local project = stringify(meta.project, "")
  local licence = stringify(meta.licence)
  local disclosure = stringify(meta.disclosure)

  local blocks = {}

  table.insert(blocks, cover_logo())
  table.insert(blocks, styled_para(title, active.prefix .. "CoverTitle"))
  table.insert(blocks, styled_para(subtitle, active.prefix .. "CoverSubtitle"))
  if client ~= "" then
    table.insert(blocks, styled_para("Client: " .. client, active.prefix .. "CoverMeta"))
  end
  if project ~= "" then
    table.insert(blocks, styled_para("Project: " .. project, active.prefix .. "CoverMeta"))
  end
  table.insert(blocks, styled_para("Prepared by " .. author .. " | " .. date, active.prefix .. "CoverMeta"))
  table.insert(blocks, page_break())

  table.insert(blocks, pandoc.Header(1, "Licence and Disclosure"))
  table.insert(blocks, pandoc.Header(2, "Licence"))
  table.insert(blocks, pandoc.Para({ pandoc.Str(licence) }))
  table.insert(blocks, pandoc.Header(2, "Disclosure"))
  table.insert(blocks, pandoc.Para({ pandoc.Str(disclosure) }))
  table.insert(blocks, page_break())

  table.insert(blocks, toc_field())
  table.insert(blocks, page_break())

  for _, block in ipairs(doc.blocks) do
    if block.t ~= "HorizontalRule" then
      table.insert(blocks, block)
    end
  end

  doc.blocks = blocks
  doc.meta.title = nil
  doc.meta.subtitle = nil
  doc.meta.author = nil
  doc.meta.date = nil
  return doc
end
