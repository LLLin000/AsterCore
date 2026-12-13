package asterviz

import (
	"errors"
	"fmt"
	"strings"
)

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
// Operates deterministically with 0 LLM calls and increments s.Revision.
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
	s.Spec.Components = append(s.Spec.Components, comp)
	s.Spec.Components[pIdx].Children = insertChildID(s.Spec.Components[pIdx].Children, comp.ID, index)
	s.Revision++
	return nil
}

// RemoveComponent removes compID and unlinks it from any parent's Children list.
// Refuses to remove the root component.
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
	for i := range s.Spec.Components {
		s.Spec.Components[i].Children = removeChildID(s.Spec.Components[i].Children, compID)
	}
	s.Spec.Components = append(s.Spec.Components[:idx], s.Spec.Components[idx+1:]...)
	s.Revision++
	return nil
}

// MoveComponent detaches compID from its current parent(s) and attaches it under newParentID at index.
// Prevents cycles (e.g. moving a parent under its own descendant).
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

// SetComponentPresentation updates a component's independent 3 visual dimensions (Density, Abstraction, WidthMode).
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
	if density != "" {
		if !IsValidDensity(density) {
			return fmt.Errorf("invalid density %q", density)
		}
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
