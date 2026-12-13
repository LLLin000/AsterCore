package asterviz

import (
	"errors"
	"fmt"
	"strings"
)

func cloneComponents(src []ComponentDecl) []ComponentDecl {
	if src == nil {
		return nil
	}
	out := make([]ComponentDecl, len(src))
	for i, c := range src {
		cp := c
		if c.Children != nil {
			cp.Children = append([]string(nil), c.Children...)
		}
		if c.Bindings != nil {
			cp.Bindings = make(map[string]string, len(c.Bindings))
			for k, v := range c.Bindings {
				cp.Bindings[k] = v
			}
		}
		if c.Props != nil {
			cp.Props = make(map[string]any, len(c.Props))
			for k, v := range c.Props {
				cp.Props[k] = v
			}
		}
		if c.Template != nil {
			tpl := *c.Template
			cp.Template = &tpl
		}
		if c.OnClick != nil {
			oc := *c.OnClick
			cp.OnClick = &oc
		}
		out[i] = cp
	}
	return out
}

func (s *InteractiveScene) pushUndoSnapshot() {
	if s == nil {
		return
	}
	s.undoStack = append(s.undoStack, cloneComponents(s.Spec.Components))
	if len(s.undoStack) > 64 {
		s.undoStack = s.undoStack[len(s.undoStack)-64:]
	}
	s.redoStack = nil
}

// CanUndo reports whether a component-tree edit can be undone.
func (s *InteractiveScene) CanUndo() bool {
	return s != nil && len(s.undoStack) > 0
}

// CanRedo reports whether an undone component-tree edit can be reapplied.
func (s *InteractiveScene) CanRedo() bool {
	return s != nil && len(s.redoStack) > 0
}

// UndoEdit restores the previous component tree state deterministically (0 LLM calls).
func (s *InteractiveScene) UndoEdit() error {
	if !s.CanUndo() {
		return errors.New("nothing to undo")
	}
	s.redoStack = append(s.redoStack, cloneComponents(s.Spec.Components))
	last := s.undoStack[len(s.undoStack)-1]
	s.undoStack = s.undoStack[:len(s.undoStack)-1]
	s.Spec.Components = last
	s.Revision++
	return nil
}

// RedoEdit reapplies the last undone component tree state deterministically (0 LLM calls).
func (s *InteractiveScene) RedoEdit() error {
	if !s.CanRedo() {
		return errors.New("nothing to redo")
	}
	s.undoStack = append(s.undoStack, cloneComponents(s.Spec.Components))
	last := s.redoStack[len(s.redoStack)-1]
	s.redoStack = s.redoStack[:len(s.redoStack)-1]
	s.Spec.Components = last
	s.Revision++
	return nil
}

func (s *InteractiveScene) findCompIndex(id string) int {
	for i := range s.Spec.Components {
		if s.Spec.Components[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *InteractiveScene) isDescendant(ancestorID, targetID string) bool {
	if ancestorID == targetID {
		return true
	}
	byID := make(map[string]ComponentDecl, len(s.Spec.Components))
	for _, c := range s.Spec.Components {
		byID[c.ID] = c
	}
	visited := map[string]bool{}
	var dfs func(id string) bool
	dfs = func(id string) bool {
		if visited[id] {
			return false
		}
		visited[id] = true
		if id == targetID {
			return true
		}
		c, ok := byID[id]
		if !ok {
			return false
		}
		for _, ch := range c.Children {
			if dfs(ch) {
				return true
			}
		}
		return false
	}
	return dfs(ancestorID)
}

func insertChildID(children []string, id string, index int) []string {
	out := make([]string, 0, len(children)+1)
	if index < 0 || index >= len(children) {
		out = append(out, children...)
		out = append(out, id)
		return out
	}
	out = append(out, children[:index]...)
	out = append(out, id)
	out = append(out, children[index:]...)
	return out
}

func removeChildID(children []string, id string) []string {
	out := make([]string, 0, len(children))
	for _, c := range children {
		if c != id {
			out = append(out, c)
		}
	}
	return out
}

// AddComponent inserts comp into parentID's Children at index (or appends if index < 0).
func (s *InteractiveScene) AddComponent(parentID string, comp ComponentDecl, index int) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	comp.ID = strings.TrimSpace(comp.ID)
	if comp.ID == "" {
		return errors.New("component ID is required")
	}
	if s.findCompIndex(comp.ID) >= 0 {
		return fmt.Errorf("component %q already exists", comp.ID)
	}
	pIdx := s.findCompIndex(parentID)
	if pIdx < 0 {
		return fmt.Errorf("parent component %q not found", parentID)
	}
	s.pushUndoSnapshot()
	s.Spec.Components = append(s.Spec.Components, comp)
	s.Spec.Components[pIdx].Children = insertChildID(s.Spec.Components[pIdx].Children, comp.ID, index)
	s.Revision++
	return nil
}

// RemoveComponent removes compID and unlinks it from any parent's Children list.
func (s *InteractiveScene) RemoveComponent(compID string) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	if compID == s.Spec.Root {
		return fmt.Errorf("cannot remove root component %q", compID)
	}
	idx := s.findCompIndex(compID)
	if idx < 0 {
		return fmt.Errorf("component %q not found", compID)
	}
	s.pushUndoSnapshot()
	for i := range s.Spec.Components {
		s.Spec.Components[i].Children = removeChildID(s.Spec.Components[i].Children, compID)
	}
	s.Spec.Components = append(s.Spec.Components[:idx], s.Spec.Components[idx+1:]...)
	s.Revision++
	return nil
}

// MoveComponent detaches compID from its current parent(s) and attaches it under newParentID at index.
func (s *InteractiveScene) MoveComponent(compID, newParentID string, index int) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	if compID == s.Spec.Root {
		return fmt.Errorf("cannot move root component %q", compID)
	}
	if s.findCompIndex(compID) < 0 {
		return fmt.Errorf("component %q not found", compID)
	}
	npIdx := s.findCompIndex(newParentID)
	if npIdx < 0 {
		return fmt.Errorf("target parent %q not found", newParentID)
	}
	if s.isDescendant(compID, newParentID) {
		return fmt.Errorf("cannot move %q into its own descendant %q", compID, newParentID)
	}
	s.pushUndoSnapshot()
	for i := range s.Spec.Components {
		s.Spec.Components[i].Children = removeChildID(s.Spec.Components[i].Children, compID)
	}
	s.Spec.Components[npIdx].Children = insertChildID(s.Spec.Components[npIdx].Children, compID, index)
	s.Revision++
	return nil
}

// RebindComponent updates a component's explicit Bindings and/or DataRef without LLM intervention.
func (s *InteractiveScene) RebindComponent(compID string, bindings map[string]string, dataRef string) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	idx := s.findCompIndex(compID)
	if idx < 0 {
		return fmt.Errorf("component %q not found", compID)
	}
	s.pushUndoSnapshot()
	if bindings != nil {
		cp := make(map[string]string, len(bindings))
		for k, v := range bindings {
			cp[k] = v
		}
		s.Spec.Components[idx].Bindings = cp
	}
	if strings.TrimSpace(dataRef) != "" {
		s.Spec.Components[idx].DataRef = strings.TrimSpace(dataRef)
	}
	s.Revision++
	return nil
}

// SetComponentPresentation updates a component's independent 3 visual dimensions.
func (s *InteractiveScene) SetComponentPresentation(
	compID string,
	density DensityLevel,
	abstraction AbstractionLevel,
	widthMode WidthMode,
) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	idx := s.findCompIndex(compID)
	if idx < 0 {
		return fmt.Errorf("component %q not found", compID)
	}
	if density != "" && !IsValidDensity(density) {
		return fmt.Errorf("invalid density %q", density)
	}
	s.pushUndoSnapshot()
	if density != "" {
		s.Spec.Components[idx].Density = density
	}
	if abstraction != "" {
		s.Spec.Components[idx].Abstraction = abstraction
	}
	if widthMode != "" {
		s.Spec.Components[idx].WidthMode = widthMode
	}
	s.Revision++
	return nil
}

// UpdateComponent applies mut to the component matching compID, pushing an undo snapshot and bumping Revision.
func (s *InteractiveScene) UpdateComponent(compID string, mut func(*ComponentDecl)) error {
	if s == nil {
		return errors.New("nil InteractiveScene")
	}
	if mut == nil {
		return errors.New("mutator function is required")
	}
	idx := s.findCompIndex(compID)
	if idx < 0 {
		return fmt.Errorf("component %q not found", compID)
	}
	s.pushUndoSnapshot()
	mut(&s.Spec.Components[idx])
	s.Revision++
	return nil
}

// ParentOf returns the parent component ID, child index, and sibling count for compID.
func (s *InteractiveScene) ParentOf(compID string) (parentID string, index int, siblingCount int, ok bool) {
	if s == nil || compID == "" {
		return "", -1, 0, false
	}
	for _, c := range s.Spec.Components {
		for i, ch := range c.Children {
			if ch == compID {
				return c.ID, i, len(c.Children), true
			}
		}
	}
	return "", -1, 0, false
}
