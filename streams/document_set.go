package streams

import (
	"github.com/EmissarySocial/hannibal/property"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/convert"
)

// SetProperty sets an individual property within this document.
func (document *Document) SetProperty(property string, value any) {

	// RULE: A nil Document has nowhere to keep the property
	if document == nil {
		return
	}

	document.value = document.getValue().Set(property, unwrap(value))
}

// RemoveProperty removes a property from the document. On a list, it removes the property
// from the first item. It changes the document's own map, so Clone first to keep the original.
func (document *Document) RemoveProperty(name string) {

	// RULE: A nil Document has no property to remove
	if document == nil {
		return
	}

	// Only a map holds properties. A string or a number has none to remove.
	if value, isMap := document.getValue().Head().(property.Map); isMap {
		delete(value, name)
	}
}

// SetString sets a string property on the document, and returns TRUE if it wrote a value. On a
// list, it sets the property of the first item. With no values, it removes the property.
func (document *Document) SetString(name string, value ...string) bool {

	// RULE: A nil Document has nowhere to keep the property
	if document == nil {
		return false
	}

	// RULE: A property with no values is left out, and is never written as null
	if len(value) == 0 {
		document.RemoveProperty(name)
		return false
	}

	if len(value) == 1 {
		document.value = document.getValue().Set(name, value[0])
		return true
	}

	document.value = document.getValue().Set(name, value)
	return true
}

// Append appends a value to a property on the document
func (document *Document) Append(name string, value any) bool {

	// RULE: A nil Document has nowhere to keep the property
	if document == nil {
		return false
	}

	value = unwrap(value)

	// RULE: If the value is empty, then NOOP
	if value == "" {
		return false
	}

	// Read the current values via the unwrapped raw value. Passing the Document
	// wrapper to SliceOfAny would seed a phantom "" and drop the prior contents.
	currentValue := convert.SliceOfAny(document.Get(name).Value())
	newValue := append(currentValue, value)

	document.value = document.getValue().Set(name, newValue)
	return true
}

// AppendString appends a string to a property on the document
func (document *Document) AppendString(name string, value string) bool {

	// RULE: A nil Document has nowhere to keep the property
	if document == nil {
		return false
	}

	// RULE: If the value is empty, then NOOP
	if value == "" {
		return false
	}

	// Read the current values via the unwrapped raw value. Passing the Document
	// wrapper to SliceOfAny would seed a phantom "" and drop the prior contents.
	currentValue := convert.SliceOfAny(document.Get(name).Value())
	newValue := append(currentValue, value)

	document.value = document.getValue().Set(name, newValue)
	return true
}

/******************************************
 * Set/Append Helpers
 ******************************************/

// SetID sets the "id" property of the document
func (document *Document) SetID(value string) bool {
	return document.SetString(vocab.PropertyID, value)
}

// SetTo sets the "to" property of the document
func (document *Document) SetTo(value ...string) bool {
	return document.SetString(vocab.PropertyTo, value...)
}

// SetBTo sets the "bto" property of the document
func (document *Document) SetBTo(value ...string) bool {
	return document.SetString(vocab.PropertyBTo, value...)
}

// SetCC sets the "cc" property of the document
func (document *Document) SetCC(value ...string) bool {
	return document.SetString(vocab.PropertyCC, value...)
}

// SetBCC sets the "bcc" property of the document
func (document *Document) SetBCC(value ...string) bool {
	return document.SetString(vocab.PropertyBCC, value...)
}

// AppendTo appends a value to the "to" property of the document
func (document *Document) AppendTo(value string) bool {
	return document.AppendString(vocab.PropertyTo, value)
}

// AppendBTo appends a value to the "bto" property of the document
func (document *Document) AppendBTo(value string) bool {
	return document.AppendString(vocab.PropertyBTo, value)
}

// AppendCC appends a value to the "cc" property of the document
func (document *Document) AppendCC(value string) bool {
	return document.AppendString(vocab.PropertyCC, value)
}

// AppendBCC appends a value to the "bcc" property of the document
func (document *Document) AppendBCC(value string) bool {
	return document.AppendString(vocab.PropertyBCC, value)
}
