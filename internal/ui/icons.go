package ui

import "github.com/gogpu/ui/icon"

func stroke(name string, ops ...icon.PathOp) icon.IconData {
	return icon.IconData{Name: name, ViewBox: 24, Ops: ops}
}

var (
	iconFolderPlus = stroke("new-folder", icon.Move(3, 6), icon.Line(10, 6), icon.Line(12, 9), icon.Line(21, 9), icon.Line(21, 20), icon.Line(3, 20), icon.ClosePath(), icon.Move(12, 11), icon.Line(12, 17), icon.Move(9, 14), icon.Line(15, 14))
	iconSide       = stroke("side",
		icon.Move(4, 4), icon.Line(20, 4), icon.Line(20, 20), icon.Line(4, 20), icon.ClosePath(),
		icon.Move(9, 4), icon.Line(9, 20),
	)
	iconForward = stroke("forward",
		icon.Move(4, 12), icon.Line(20, 12),
		icon.Move(20, 12), icon.Line(14, 6),
		icon.Move(20, 12), icon.Line(14, 18),
	)
	iconLink = stroke("link",
		icon.Move(9, 15), icon.Line(15, 9),
		icon.Move(8, 10), icon.Line(8, 16), icon.Line(14, 16),
		icon.Move(10, 8), icon.Line(16, 8), icon.Line(16, 14),
	)
	iconImage = stroke("image",
		icon.Move(4, 5), icon.Line(20, 5), icon.Line(20, 19), icon.Line(4, 19), icon.ClosePath(),
		icon.Move(4, 15), icon.Line(9, 10), icon.Line(13, 14), icon.Line(16, 12), icon.Line(20, 15),
	)
	iconTable = stroke("table",
		icon.Move(4, 4), icon.Line(20, 4), icon.Line(20, 20), icon.Line(4, 20), icon.ClosePath(),
		icon.Move(4, 10), icon.Line(20, 10),
		icon.Move(12, 4), icon.Line(12, 20),
	)
	iconCode = stroke("code",
		icon.Move(9, 7), icon.Line(4, 12), icon.Line(9, 17),
		icon.Move(15, 7), icon.Line(20, 12), icon.Line(15, 17),
	)
	iconTag = stroke("tag",
		icon.Move(4, 12), icon.Line(12, 4), icon.Line(20, 4), icon.Line(20, 12), icon.Line(12, 20), icon.ClosePath(),
		icon.Move(15, 8), icon.Line(16, 9),
	)
	iconExport = stroke("export",
		icon.Move(12, 4), icon.Line(12, 15),
		icon.Move(12, 4), icon.Line(8, 8),
		icon.Move(12, 4), icon.Line(16, 8),
		icon.Move(5, 14), icon.Line(5, 20), icon.Line(19, 20), icon.Line(19, 14),
	)
	iconRail = stroke("rail",
		icon.Move(4, 4), icon.Line(20, 4), icon.Line(20, 20), icon.Line(4, 20), icon.ClosePath(),
		icon.Move(15, 4), icon.Line(15, 20),
	)
	iconList = stroke("list",
		icon.Move(5, 7), icon.Line(19, 7),
		icon.Move(5, 12), icon.Line(19, 12),
		icon.Move(5, 17), icon.Line(19, 17),
	)
	iconDoc = stroke("doc",
		icon.Move(7, 3), icon.Line(14, 3), icon.Line(18, 7), icon.Line(18, 21), icon.Line(7, 21), icon.ClosePath(),
		icon.Move(14, 3), icon.Line(14, 7), icon.Line(18, 7),
	)
	iconCopy = stroke("copy",
		icon.Move(8, 8), icon.Line(18, 8), icon.Line(18, 20), icon.Line(8, 20), icon.ClosePath(),
		icon.Move(6, 5), icon.Line(14, 5), icon.Line(14, 8),
	)
	iconClip = stroke("clip",
		icon.Move(9, 7), icon.Line(15, 7), icon.Line(15, 16), icon.Line(12, 19), icon.Line(9, 16), icon.Line(9, 10),
	)
	iconSplit = stroke("split",
		icon.Move(4, 4), icon.Line(20, 4), icon.Line(20, 20), icon.Line(4, 20), icon.ClosePath(),
		icon.Move(12, 4), icon.Line(12, 20),
	)
	iconShell = stroke("shell",
		icon.Move(4, 7), icon.Line(10, 12), icon.Line(4, 17),
		icon.Move(12, 17), icon.Line(20, 17),
	)
	iconEye = stroke("eye",
		icon.Move(3, 12), icon.Line(6, 8), icon.Line(12, 6), icon.Line(18, 8), icon.Line(21, 12),
		icon.Move(21, 12), icon.Line(18, 16), icon.Line(12, 18), icon.Line(6, 16), icon.Line(3, 12),
		icon.Move(10, 12), icon.Line(12, 10), icon.Line(14, 12), icon.Line(12, 14), icon.ClosePath(),
	)
	iconDocs = stroke("docs",
		icon.Move(4, 5), icon.Line(20, 5),
		icon.Move(7, 10), icon.Line(17, 10),
		icon.Move(10, 15), icon.Line(14, 15), icon.Line(14, 19), icon.Line(10, 19), icon.ClosePath(),
	)
	iconIgnore = stroke("ignore",
		icon.Move(12, 4), icon.Line(18, 7), icon.Line(20, 12), icon.Line(18, 17), icon.Line(12, 20),
		icon.Move(12, 20), icon.Line(6, 17), icon.Line(4, 12), icon.Line(6, 7), icon.Line(12, 4),
		icon.Move(7, 7), icon.Line(17, 17),
	)
	iconTitle = stroke("title",
		icon.Move(4, 8), icon.Line(15, 8),
		icon.Move(4, 13), icon.Line(20, 13),
		icon.Move(4, 17), icon.Line(12, 17),
	)
	iconFile = stroke("file",
		icon.Move(7, 3), icon.Line(14, 3), icon.Line(18, 7), icon.Line(18, 21), icon.Line(7, 21), icon.ClosePath(),
		icon.Move(14, 3), icon.Line(14, 7), icon.Line(18, 7),
		icon.Move(10, 14), icon.Line(15, 14),
	)
	// iconReportFolder is the virtual Reports folder at the top of a project.
	// It is filled like icon.FolderClosed, so it reads at tree size, with two
	// list bars cut out of it so it reads apart from a disk folder.
	iconReportFolder = icon.FromSVG("report-folder", 16,
		"M1,14 L15,14 L15,4 L8,4 L6.5,2 L1,2 Z "+
			"M4,7 L12,7 L12,8.4 L4,8.4 Z "+
			"M4,10 L9.5,10 L9.5,11.4 L4,11.4 Z")
	// iconReport is one report: a filled booklet with a spine and two text
	// lines cut out, unlike the folded corner of a note.
	iconReport = icon.FromSVG("report", 16,
		"M3,1 L13,1 L13,15 L3,15 Z "+
			"M5,1 L6.2,1 L6.2,15 L5,15 Z "+
			"M7.8,4.5 L11,4.5 L11,5.9 L7.8,5.9 Z "+
			"M7.8,7.5 L11,7.5 L11,8.9 L7.8,8.9 Z")
	// iconNewReport is the New report row: a filled plus at tree weight.
	iconNewReport = icon.FromSVG("new-report", 16,
		"M7.25,3 L8.75,3 L8.75,7.25 L13,7.25 L13,8.75 L8.75,8.75 "+
			"L8.75,13 L7.25,13 L7.25,8.75 L3,8.75 L3,7.25 L7.25,7.25 Z")
)

// ReportFolderIcon is the Reports folder icon in the file tree.
func ReportFolderIcon() icon.IconData { return iconReportFolder }

// ReportIcon is a report row's icon in the file tree.
func ReportIcon() icon.IconData { return iconReport }

// DocumentTools is the Zettlr-shaped toolbar. Files, Open, and Remove do
// something. The rest are named placeholders.
func FileTools() []Tool {
	return []Tool{
		{Name: "New Note", Icon: iconDoc}, {Name: "New Folder", Icon: iconFolderPlus},
		{Name: "Open", Icon: icon.FolderClosed}, {Name: "Remove", Icon: icon.Minus}, {Name: "Tag", Icon: iconTag},
	}
}

func DocumentTools() []Tool {
	return []Tool{
		{Name: "Files", Icon: iconSide},
		{Name: "Search", Icon: icon.Search},
		{Name: "Settings", Icon: icon.Gear},
		{Name: "Line numbers", Mark: "1‒3"},
		{Name: "Back", Icon: icon.ArrowBack, Gap: true},
		{Name: "Forward", Icon: iconForward},
		{Name: "Code", Icon: iconCode},
		{Name: "Link", Icon: iconLink},
		{Name: "Image", Icon: iconImage},
		{Name: "Table", Icon: iconTable},
		{Name: "Footnote", Mark: "fn"},
		{Name: "Split", Icon: iconSplit, Gap: true},
		{Name: "Shell", Icon: iconShell},
	}
}

// ExportTool is the export button. It sits on the right, beside the side panel.
func ExportTool() Tool {
	return Tool{Name: "Export", Icon: iconExport}
}

// RailTool is the right sidebar button. It sits at the far right of the menu bar.
func RailTool() Tool {
	return Tool{Name: "Outline", Icon: iconRail}
}
