## Hannibal / property

This package wraps common data values with the conversions used throughout ActivityStreams. JSON-LD allows the same piece of data to be represented in several shapes — a bare value, a single-element array, or a map keyed by `id` — and this wrapper gives you safe access to the underlying value no matter which shape it arrived in, even in the presence of `nil` values, slices, or nested maps.

### Usage

```go
value := property.NewValue("http://foo.com")

value.Raw() // returns "http://foo.com"

// Treat any value as an array
value.Len()         // returns 1
value.Head().Raw()  // returns "http://foo.com"
value.Tail().IsNil() // returns true (nothing after the first element)

// Treat any value as a map (JSON-LD represents a bare URL as {"id": "..."})
value.Map()                  // returns map[string]any{"id": "http://foo.com"}

// Set returns a new value with the property applied
named := value.Set("name", "Foo")
named.Get("name").Raw()      // returns "Foo"
```

## Interfaces

Everything implements the `property.Value` interface, which provides the low-level operations for reading, writing, and transforming values: `Get`, `Set`, `Head`, `Tail`, `Len`, `IsNil`, `Map`, `Raw`, and `Clone`. You can implement this interface in your own package to use custom types with the rest of the Hannibal library.

`NewValue` reads a nil pointer as `Nil`, even when its type implements `Value`, so no method is ever called on one. A `Slice` reads through lists nested inside lists, up to 10,000 levels, which is also `encoding/json`'s limit. A list that contains itself reads as `Nil`, and `Set` leaves it unchanged.

### Copying a value

`Clone` returns a deep copy that shares no map or slice with the original. `Map` and `Slice` copy through [rosetta/deep](https://github.com/benpate/rosetta/tree/main/deep), so a value that `deep.Clone` refuses, such as a pointer, a channel, a function, or a map that contains itself, makes `Clone` return an error instead of a copy. The scalar types return themselves.

`Map`, `Slice`, and `Time` implement `deep.Cloner`, so `deep.Clone` copies them wherever they are held and keeps their type. A custom `Value` that holds a map, a slice, or a pointer should implement `deep.Cloner` too, or `deep.Clone` will refuse it. Its `DeepClone` passes `counter.Next()` to `deep.CloneWith` for each value it holds.
