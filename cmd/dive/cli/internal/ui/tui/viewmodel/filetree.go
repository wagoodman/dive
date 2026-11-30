package viewmodel

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/lunixbochs/vtclean"

	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/filetree"
	"github.com/wagoodman/dive/cmd/dive/cli/internal/ui/tui/format"
	"github.com/wagoodman/dive/internal/log"
)

// errStopVisit ends a tree walk early once the visitor found what it was looking for.
var errStopVisit = errors.New("stop visit")

// FileTreeViewModel holds the UI objects and data models for populating the right pane. Specifically, the pane that
// shows selected layer or aggregate file ASCII tree.
type FileTreeViewModel struct {
	ModelTree  *filetree.FileTree
	ViewTree   *filetree.FileTree
	layerCount int
	comparer   *filetree.Comparer

	constrainedRealEstate bool

	CollapseAll                 bool
	ShowAttributes              bool
	unconstrainedShowAttributes bool
	HiddenDiffTypes             []bool
	sortOrder                   filetree.SortOrder
	TreeIndex                   int
	bufferIndex                 int
	bufferIndexLowerBound       int

	refHeight int
	refWidth  int

	Buffer bytes.Buffer
}

// NewFileTreeViewModel creates a new view object attached the global [gocui] screen object.
func NewFileTreeViewModel(cfg tui.Config, initialLayer int) (treeViewModel *FileTreeViewModel, err error) {
	treeViewModel = new(FileTreeViewModel)

	comparer := filetree.NewComparer(cfg.Analysis.Image)
	initialTree, err := comparer.GetTree(filetree.NewTreeIndexKey(0, initialLayer, initialLayer, initialLayer))
	if err != nil {
		return nil, err
	}

	// populate main fields
	treeViewModel.ShowAttributes = cfg.Preferences.ShowFiletreeAttributes
	treeViewModel.unconstrainedShowAttributes = treeViewModel.ShowAttributes
	treeViewModel.CollapseAll = cfg.Preferences.CollapseFiletreeDirectory
	treeViewModel.ModelTree = initialTree
	if treeViewModel.CollapseAll {
		setCollapsed(initialTree, true)
	}
	treeViewModel.layerCount = len(cfg.Analysis.Image.Layers)
	treeViewModel.comparer = comparer
	treeViewModel.HiddenDiffTypes = make([]bool, 4)

	hiddenTypes := cfg.Preferences.FiletreeDiffHide
	for _, hType := range hiddenTypes {
		switch t := strings.ToLower(hType); t {
		case "added":
			treeViewModel.HiddenDiffTypes[filetree.Added] = true
		case "removed":
			treeViewModel.HiddenDiffTypes[filetree.Removed] = true
		case "modified":
			treeViewModel.HiddenDiffTypes[filetree.Modified] = true
		case "unmodified":
			treeViewModel.HiddenDiffTypes[filetree.Unmodified] = true
		default:
			return nil, fmt.Errorf("unknown diff.hide value: %s", t)
		}
	}

	return treeViewModel, treeViewModel.SetTreeByLayer(0, 0, initialLayer, initialLayer)
}

// Setup initializes the UI concerns within the context of a global [gocui] view object.
func (vm *FileTreeViewModel) Setup(lowerBound, height int) {
	vm.bufferIndexLowerBound = lowerBound
	vm.refHeight = height
}

// height returns the current height and considers the header
func (vm *FileTreeViewModel) height() int {
	if vm.ShowAttributes {
		return vm.refHeight - 1
	}
	return vm.refHeight
}

// bufferIndexUpperBound returns the current upper bounds for the view
func (vm *FileTreeViewModel) bufferIndexUpperBound() int {
	return vm.bufferIndexLowerBound + vm.height()
}

// IsVisible indicates if the file tree view pane is currently initialized
func (vm *FileTreeViewModel) IsVisible() bool {
	return vm != nil
}

// ResetCursor moves the cursor back to the top of the buffer and translates to the top of the buffer.
func (vm *FileTreeViewModel) ResetCursor() {
	vm.TreeIndex = 0
	vm.bufferIndex = 0
	vm.bufferIndexLowerBound = 0
}

// SetTreeByLayer populates the view model by stacking the indicated image layer file trees.
func (vm *FileTreeViewModel) SetTreeByLayer(bottomTreeStart, bottomTreeStop, topTreeStart, topTreeStop int) error {
	if topTreeStop > vm.layerCount-1 {
		return fmt.Errorf("invalid layer index given: %d of %d", topTreeStop, vm.layerCount-1)
	}
	newTree, err := vm.comparer.GetTree(filetree.NewTreeIndexKey(bottomTreeStart, bottomTreeStop, topTreeStart, topTreeStop))
	if err != nil {
		return fmt.Errorf("unable to fetch layer tree from cache: %w", err)
	}

	// dirs this tree adds follow collapse all, the ones already shown keep their state (copied below). Cached trees
	// are reset both ways, they may still hold the state of an earlier collapse all
	if newTree != vm.ModelTree {
		setCollapsed(newTree, vm.CollapseAll)
	}

	// preserve vm state on copy
	visitor := func(node *filetree.FileNode) error {
		newNode, err := newTree.GetNode(node.Path())
		if err == nil {
			newNode.Data.ViewInfo = node.Data.ViewInfo
		}
		return nil
	}
	err = vm.ModelTree.VisitDepthChildFirst(visitor, nil)
	if err != nil {
		return fmt.Errorf("unable to propagate layer tree: %w", err)
	}

	// cached trees carry their own sort order, the user's choice applies to all of them
	newTree.SortOrder = vm.sortOrder
	vm.ModelTree = newTree
	return nil
}

// CursorUp performs the internal view's buffer adjustments on cursor up. Note: this is independent of the gocui buffer.
func (vm *FileTreeViewModel) CursorUp() bool {
	if vm.TreeIndex <= 0 {
		return false
	}
	vm.TreeIndex--
	if vm.TreeIndex < vm.bufferIndexLowerBound {
		vm.bufferIndexLowerBound--
	}
	if vm.bufferIndex > 0 {
		vm.bufferIndex--
	}
	return true
}

// CursorDown performs the internal view's buffer adjustments on cursor down. Note: this is independent of the gocui buffer.
func (vm *FileTreeViewModel) CursorDown() bool {
	if vm.TreeIndex >= vm.ModelTree.VisibleSize() {
		return false
	}
	vm.TreeIndex++
	if vm.TreeIndex > vm.bufferIndexUpperBound() {
		vm.bufferIndexLowerBound++
	}
	vm.bufferIndex++
	if vm.bufferIndex > vm.height() {
		vm.bufferIndex = vm.height()
	}
	return true
}

func (vm *FileTreeViewModel) CurrentNode() *filetree.FileNode {
	return vm.getAbsPositionNode()
}

// CursorLeft moves the cursor up until we reach the Parent Node or top of the tree
func (vm *FileTreeViewModel) CursorLeft() error {
	var visitor func(*filetree.FileNode) error
	var dfsCounter, newIndex int
	oldIndex := vm.TreeIndex
	currentNode := vm.getAbsPositionNode()

	if currentNode == nil {
		return nil
	}
	parentPath := currentNode.Parent.Path()

	visitor = func(curNode *filetree.FileNode) error {
		if strings.Compare(parentPath, curNode.Path()) == 0 {
			newIndex = dfsCounter
		}
		dfsCounter++
		return nil
	}

	err := vm.ModelTree.VisitDepthParentFirst(visitor, visibleRowEvaluator())
	if err != nil {
		return fmt.Errorf("unable to propagate tree on cursorLeft: %w", err)
	}

	vm.TreeIndex = newIndex
	moveIndex := oldIndex - newIndex
	if newIndex < vm.bufferIndexLowerBound {
		vm.bufferIndexLowerBound = vm.TreeIndex
	}

	if vm.bufferIndex > moveIndex {
		vm.bufferIndex -= moveIndex
	} else {
		vm.bufferIndex = 0
	}

	return nil
}

// CursorRight descends into directory expanding it if needed
func (vm *FileTreeViewModel) CursorRight() error {
	node := vm.getAbsPositionNode()
	if node == nil {
		return nil
	}

	if !node.Data.FileInfo.IsDir {
		return nil
	}

	if len(node.Children) == 0 {
		return nil
	}

	if node.Data.ViewInfo.Collapsed {
		node.Data.ViewInfo.Collapsed = false
	}

	vm.TreeIndex++
	if vm.TreeIndex > vm.bufferIndexUpperBound() {
		vm.bufferIndexLowerBound++
	}

	vm.bufferIndex++
	if vm.bufferIndex > vm.height() {
		vm.bufferIndex = vm.height()
	}

	return nil
}

// PageDown moves to next page putting the cursor on top
func (vm *FileTreeViewModel) PageDown() error {
	nextBufferIndexLowerBound := vm.bufferIndexLowerBound + vm.height()
	nextBufferIndexUpperBound := nextBufferIndexLowerBound + vm.height()

	// todo: this work should be saved or passed to render...
	treeString := vm.ViewTree.StringBetween(nextBufferIndexLowerBound, nextBufferIndexUpperBound, vm.ShowAttributes)
	lines := strings.Split(treeString, "\n")

	newLines := len(lines) - 1
	if vm.height() >= newLines {
		nextBufferIndexLowerBound = vm.bufferIndexLowerBound + newLines
	}

	vm.bufferIndexLowerBound = nextBufferIndexLowerBound

	// a full page holds height()+1 rows but the window only moved by height(), so derive the row instead of shifting it
	vm.TreeIndex = max(vm.TreeIndex, nextBufferIndexLowerBound)
	vm.bufferIndex = vm.TreeIndex - nextBufferIndexLowerBound

	return nil
}

// PageUp moves to previous page putting the cursor on top
func (vm *FileTreeViewModel) PageUp() error {
	nextBufferIndexLowerBound := vm.bufferIndexLowerBound - vm.height()
	nextBufferIndexUpperBound := nextBufferIndexLowerBound + vm.height()

	// todo: this work should be saved or passed to render...
	treeString := vm.ViewTree.StringBetween(nextBufferIndexLowerBound, nextBufferIndexUpperBound, vm.ShowAttributes)
	lines := strings.Split(treeString, "\n")

	newLines := len(lines) - 2
	if vm.height() >= newLines {
		nextBufferIndexLowerBound = vm.bufferIndexLowerBound - newLines
	}

	vm.bufferIndexLowerBound = nextBufferIndexLowerBound

	if vm.TreeIndex > (nextBufferIndexUpperBound - 1) {
		vm.TreeIndex = nextBufferIndexLowerBound
	}
	vm.bufferIndex = vm.TreeIndex - nextBufferIndexLowerBound
	return nil
}

// getAbsPositionNode determines the selected screen cursor's location in the file tree, returning the selected FileNode.
func (vm *FileTreeViewModel) getAbsPositionNode() (node *filetree.FileNode) {
	var dfsCounter int

	visitor := func(curNode *filetree.FileNode) error {
		if dfsCounter == vm.TreeIndex {
			node = curNode
			return errStopVisit
		}
		dfsCounter++
		return nil
	}

	err := vm.ModelTree.VisitDepthParentFirst(visitor, visibleRowEvaluator())
	if err != nil && !errors.Is(err, errStopVisit) {
		log.WithFields("error", err).Debug("unable to propagate tree on getAbsPositionNode")
	}

	return node
}

// visibleRowEvaluator selects the nodes that take up a row in the rendered tree, so cursor indexes map to nodes
// consistently across all navigation operations. The active filter is not checked here: Update already folds it
// into the Hidden flag (keeping ancestors of matches visible), same as what gets rendered.
func visibleRowEvaluator() filetree.VisitEvaluator {
	return func(curNode *filetree.FileNode) bool {
		// the tree root is evaluated too and has no parent
		parentCollapsed := curNode.Parent != nil && curNode.Parent.Data.ViewInfo.Collapsed
		return !parentCollapsed && !curNode.Data.ViewInfo.Hidden
	}
}

// ToggleCollapse will collapse/expand the selected FileNode.
func (vm *FileTreeViewModel) ToggleCollapse() error {
	node := vm.getAbsPositionNode()
	if node != nil && node.Data.FileInfo.IsDir {
		node.Data.ViewInfo.Collapsed = !node.Data.ViewInfo.Collapsed
	}
	return nil
}

// ToggleCollapseAll will collapse/expand the all directories.
func (vm *FileTreeViewModel) ToggleCollapseAll() error {
	vm.CollapseAll = !vm.CollapseAll
	setCollapsed(vm.ModelTree, vm.CollapseAll)
	return nil
}

// setCollapsed collapses or expands every directory in the tree.
func setCollapsed(tree *filetree.FileTree, collapsed bool) {
	visitor := func(curNode *filetree.FileNode) error {
		curNode.Data.ViewInfo.Collapsed = collapsed
		return nil
	}

	evaluator := func(curNode *filetree.FileNode) bool {
		return curNode.Data.FileInfo.IsDir
	}

	err := tree.VisitDepthChildFirst(visitor, evaluator)
	if err != nil {
		log.WithFields("error", err).Debug("unable to propagate tree on setCollapsed")
	}
}

// ToggleSortOrder will toggle the sort order in which files are displayed
func (vm *FileTreeViewModel) ToggleSortOrder() error {
	vm.sortOrder = (vm.sortOrder + 1) % filetree.NumSortOrderConventions
	vm.ModelTree.SortOrder = vm.sortOrder

	return nil
}

func (vm *FileTreeViewModel) ConstrainLayout() {
	if !vm.constrainedRealEstate {
		vm.constrainedRealEstate = true
		vm.unconstrainedShowAttributes = vm.ShowAttributes
		vm.ShowAttributes = false
	}
}

func (vm *FileTreeViewModel) ExpandLayout() {
	if vm.constrainedRealEstate {
		vm.ShowAttributes = vm.unconstrainedShowAttributes
		vm.constrainedRealEstate = false
	}
}

// ToggleAttributes will hi
func (vm *FileTreeViewModel) ToggleAttributes() error {
	// ignore any attempt to show the attributes when the layout is constrained
	if vm.constrainedRealEstate {
		return nil
	}
	vm.ShowAttributes = !vm.ShowAttributes
	return nil
}

// ToggleShowDiffType will show/hide the selected DiffType in the filetree pane.
func (vm *FileTreeViewModel) ToggleShowDiffType(diffType filetree.DiffType) {
	vm.HiddenDiffTypes[diffType] = !vm.HiddenDiffTypes[diffType]
}

// Update refreshes the state objects for future rendering.
func (vm *FileTreeViewModel) Update(filterRegex *regexp.Regexp, width, height int) error {
	vm.refWidth = width
	vm.refHeight = height

	// the cursor follows the selected node when rows above it appear or disappear (filter or diff type changes)
	selected := vm.getAbsPositionNode()

	// keep the vm selection in parity with the current DiffType selection
	err := vm.ModelTree.VisitDepthChildFirst(func(node *filetree.FileNode) error {
		// dir sizes only count visible rows, so they change with the hidden flags
		node.Size = -1
		node.Data.ViewInfo.Hidden = vm.HiddenDiffTypes[node.Data.DiffType]
		visibleChild := false
		for _, child := range node.Children {
			if !child.Data.ViewInfo.Hidden {
				visibleChild = true
				node.Data.ViewInfo.Hidden = false
			}
		}
		// hide nodes that do not match the current file filter regex (also don't unhide nodes that are already hidden)
		if filterRegex != nil && !visibleChild && !node.Data.ViewInfo.Hidden {
			match := filterRegex.FindString(node.Path())
			node.Data.ViewInfo.Hidden = len(match) == 0
		}
		return nil
	}, nil)

	if err != nil {
		return fmt.Errorf("unable to propagate vm model tree: %w", err)
	}

	// make a new tree with only visible nodes
	vm.ViewTree = vm.ModelTree.Copy()
	err = vm.ViewTree.VisitDepthParentFirst(func(node *filetree.FileNode) error {
		if node.Data.ViewInfo.Hidden {
			err1 := vm.ViewTree.RemovePath(node.Path())
			if err1 != nil {
				return err1
			}
		}
		return nil
	}, nil)

	if err != nil {
		return fmt.Errorf("unable to propagate vm view tree: %w", err)
	}

	if row := vm.rowOf(selected); row >= 0 {
		vm.TreeIndex = row
	}
	vm.clampCursor()
	return nil
}

// rowOf returns the row of the given node, or of its nearest visible ancestor when it is hidden, or -1 when neither
// is visible.
func (vm *FileTreeViewModel) rowOf(node *filetree.FileNode) int {
	var chain []*filetree.FileNode
	for n := node; n != nil; n = n.Parent {
		chain = append(chain, n)
	}
	if len(chain) == 0 || chain[len(chain)-1] != vm.ModelTree.Root {
		return -1
	}

	// a row is visible when it and all of its ancestors pass the evaluator, so walk down from the root to find the
	// deepest one that does (the root itself never takes a row)
	visible := visibleRowEvaluator()
	var target *filetree.FileNode
	for i := len(chain) - 1; i >= 0 && visible(chain[i]); i-- {
		if chain[i] != vm.ModelTree.Root {
			target = chain[i]
		}
	}
	if target == nil {
		return -1
	}

	row := 0
	err := vm.ModelTree.VisitDepthParentFirst(func(curNode *filetree.FileNode) error {
		if curNode == target {
			return errStopVisit
		}
		row++
		return nil
	}, visible)
	if !errors.Is(err, errStopVisit) {
		if err != nil {
			log.WithFields("error", err).Debug("unable to propagate tree on rowOf")
		}
		return -1
	}
	return row
}

// clampCursor keeps the cursor on a visible row and inside the pane after the number of visible rows or the pane
// height changed (filter edits, hidden diff types, collapsing, resizing).
func (vm *FileTreeViewModel) clampCursor() {
	// note: VisibleSize is the index of the last visible row
	last := max(vm.ModelTree.VisibleSize(), 0)
	vm.TreeIndex = min(max(vm.TreeIndex, 0), last)

	// don't leave blank rows at the bottom of the pane when there are rows above it to show instead
	lower := min(vm.bufferIndexLowerBound, max(last-vm.height(), 0))
	lower = min(max(lower, vm.TreeIndex-vm.height(), 0), vm.TreeIndex)

	vm.bufferIndexLowerBound = lower
	vm.bufferIndex = vm.TreeIndex - lower
}

// Render flushes the state objects (file tree) to the pane.
func (vm *FileTreeViewModel) Render() error {
	treeString := vm.ViewTree.StringBetween(vm.bufferIndexLowerBound, vm.bufferIndexUpperBound(), vm.ShowAttributes)
	lines := strings.Split(treeString, "\n")

	// update the contents
	vm.Buffer.Reset()
	for idx, line := range lines {
		if idx == vm.bufferIndex {
			_, err := fmt.Fprintln(&vm.Buffer, format.Selected(vtclean.Clean(line, false)))
			if err != nil {
				return err
			}
		} else {
			_, err := fmt.Fprintln(&vm.Buffer, line)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
