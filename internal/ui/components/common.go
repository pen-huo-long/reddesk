package components

import v "github.com/vivaui/viva/ui"

func Row(body func()) { v.Row().FillWidth().Items(v.Center).Gap(9).Children(body) }

func Small(s string) { v.Text(s).FontSize(13).Muted().Ellipsis() }

func Title(s string) { v.Text(s).FontSize(17).Bold() }

func Secondary(s string) bool { return v.Button(s).Outline().Clicked() }

func SecondaryBox(s string) v.Box { return v.Button(s).Outline() }
