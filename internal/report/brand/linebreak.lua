-- Pandoc's Word writer drops raw HTML. A line break becomes a break. An
-- image becomes a picture, using the same src the reader was given.
local function attr(tag, name)
  return tag:match(name .. '%s*=%s*"([^"]*)"') or tag:match(name .. "%s*=%s*'([^']*)'")
end

local function css_length(width)
  if width:match("%a$") or width:match("%%$") then
    return width
  end
  if width:match("^%d+$") then
    return width .. "px"
  end
  return width
end

function RawInline(el)
  if not el.format:match("^html") then
    return nil
  end
  if el.text:lower():match("^<br%s*/?>$") then
    return pandoc.LineBreak()
  end
  local src = attr(el.text, "src")
  if el.text:lower():match("^<img%s") and src and src ~= "" then
    local alt = attr(el.text, "alt") or ""
    local img = pandoc.Image({ pandoc.Str(alt) }, src)
    local width = attr(el.text, "width")
    if width and width ~= "" then
      img.attributes["width"] = css_length(width)
    end
    return img
  end
end
