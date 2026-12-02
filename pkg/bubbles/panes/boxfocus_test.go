package panes

import "testing"

func TestNavBoxFocus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		focus   Pane
		preview bool
		zoom    bool
		want    map[Role]bool // by role of the boxes of pane 2
		whole   bool          // the focus of the box of pane 3
	}{
		{"list has the focus", 2, false, true, map[Role]bool{List: true, Preview: false}, false},
		{"preview has the focus", 2, true, true, map[Role]bool{List: false, Preview: true}, false},
		{"unzoomed, list", 2, false, false, map[Role]bool{List: true, Preview: false}, false},
		{"another pane has the focus", 1, false, false, map[Role]bool{List: false, Preview: false}, false},
		{"pane without a preview", 3, true, false, map[Role]bool{List: false, Preview: false}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var n Nav
			n.SetFocus(tt.focus)
			l := navLayout(120, tt.focus, tt.zoom)
			if tt.preview {
				n.sub[tt.focus-1] = Preview
			}
			for _, b := range l.Boxes {
				switch b.Pane {
				case 2:
					if got := n.BoxFocus(l, b); got != tt.want[b.Role] {
						t.Errorf("pane 2 role %d: focus = %v, want %v", b.Role, got, tt.want[b.Role])
					}
				case 3:
					if got := n.BoxFocus(l, b); got != tt.whole {
						t.Errorf("pane 3: focus = %v, want %v", got, tt.whole)
					}
				}
			}
		})
	}
}
