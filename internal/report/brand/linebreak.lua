-- Pandoc's Word writer drops raw HTML, so an inline <br> (common in table
-- cells) would vanish. Turn it into a real line break for every Word export.
function RawInline(el)
  if el.format:match("^html") and el.text:lower():match("^<br%s*/?>$") then
    return pandoc.LineBreak()
  end
end
