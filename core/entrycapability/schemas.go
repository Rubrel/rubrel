package entrycapability

// The schemas of the arguments and results. The fields of an entry are not described here: they are the
// collection's JSON Schema, which content.Service validates and the collection listing returns.

const (
	noInput = `{"type":"object","additionalProperties":false}`

	listInput = `{"type":"object","additionalProperties":false,"properties":{
		"locale":{"type":"string","maxLength":35,"description":"BCP 47 tag: only entries in this locale."},
		"sort":{"type":"string","maxLength":100,"description":"Comma-separated: created_at, updated_at, slug; - first for descending. Default: the order of the collection, which is its editors' for one sorted by hand or as a tree, else -created_at."},
		"pageSize":{"type":"integer","minimum":1,"maximum":50,"description":"Default: 20."},
		"after":{"type":"string","maxLength":1024,"description":"The next value of the previous page."}}}`

	getInput = `{"type":"object","additionalProperties":false,"required":["id"],"properties":{
		"id":{"type":"string","minLength":1,"maxLength":64,"description":"Entry ID."}}}`

	createInput = `{"type":"object","additionalProperties":false,"required":["slug","data"],"properties":{
		"slug":{"type":"string","minLength":1,"maxLength":200,"description":"Lowercase slug, unique per collection and locale."},
		"locale":{"type":"string","maxLength":35,"description":"BCP 47 tag. Default: the default language of the site."},
		"data":{"type":"object","description":"The fields of the entry, matching the collection's JSON Schema. Its seo property holds what search engines and shared links show."}}}`

	translateInput = `{"type":"object","additionalProperties":false,"required":["id","locale"],"properties":{
		"id":{"type":"string","minLength":1,"maxLength":64,"description":"ID of the entry to copy."},
		"locale":{"type":"string","minLength":2,"maxLength":35,"description":"Another language of the site."},
		"slug":{"type":"string","maxLength":200,"description":"Absent takes the slug of the entry."}}}`

	updateInput = `{"type":"object","additionalProperties":false,"required":["id","updatedAt","data"],"properties":{
		"id":{"type":"string","minLength":1,"maxLength":64,"description":"Entry ID."},
		"updatedAt":{"type":"string","maxLength":40,"description":"The updatedAt of the entry as you read it: the update is refused if it changed since."},
		"slug":{"type":"string","maxLength":200,"description":"Absent keeps the slug."},
		"data":{"type":"object","description":"The top-level fields to change. A field given replaces the stored one, null removes it, an absent field is kept."}}}`

	summaryProperties = `"id":{"type":"string"},"slug":{"type":"string"},"locale":{"type":"string"},
		"status":{"type":"string"},"title":{"type":"string"},"createdAt":{"type":"string"},"updatedAt":{"type":"string"}`

	listedOutput = `{"type":"object","required":["id","slug","locale","status","createdAt","updatedAt"],"properties":{` + summaryProperties + `,
		"parent":{"type":"string","description":"In a tree, ID of the entry this one is under; absent at the root."}}}`

	summaryOutput = `{"type":"object","required":["id","slug","locale","status","createdAt","updatedAt"],"properties":{` + summaryProperties + `}}`

	listOutput = `{"type":"object","required":["entries"],"properties":{
		"entries":{"type":"array","items":` + listedOutput + `},
		"next":{"type":"string","description":"Pass it as after to read the next page."}}}`

	getOutput = `{"type":"object","required":["id","data"],"properties":{` + summaryProperties + `,
		"schemaVersion":{"type":"integer"},
		"data":{"type":"object"},
		"markdown":{"type":"string","description":"The Markdown form of the entry's block documents."}}}`

	collectionsOutput = `{"type":"object","required":["collections"],"properties":{"collections":{"type":"array","items":{
		"type":"object","required":["handle","name","toolPrefix","actions","schemaVersion","schema"],"properties":{
		"handle":{"type":"string"},"name":{"type":"string"},
		"kind":{"enum":["global","menu"],"description":"Absent for a collection of entries; a global or a menu holds one entry per locale."},
		"classification":{"type":"boolean","description":"True when its entries are terms that entries of other collections point to: put a term's ID in the reference field that takes it. toolPrefix.listUsages gives the entries that carry a term."},
		"toolPrefix":{"type":"string","description":"The tools of the collection are toolPrefix.list, .get, .createDraft and .updateDraft."},
		"actions":{"type":"array","items":{"enum":["read","create","update"]}},
		"schemaVersion":{"type":"integer"},
		"schema":{"type":"object","description":"JSON Schema of the data of the collection's entries."},
		"readOnlyFields":{"type":"array","items":{"type":"string"}}}}}}}`

	usagesOutput = `{"type":"object","required":["entries","others"],"properties":{
		"entries":{"type":"array","items":{"type":"object","required":["collection","id","slug"],"properties":{
			"collection":{"type":"string"},"id":{"type":"string"},"slug":{"type":"string"},"title":{"type":"string"},
			"published":{"type":"boolean","description":"Given for a file only: the public sees the reference, or will at the scheduled time."}}}},
		"others":{"type":"integer","description":"How many more there are: those you may not read, and those past the first hundred."}}}`

	listMediaInput = `{"type":"object","additionalProperties":false,"properties":{
		"search":{"type":"string","maxLength":200,"description":"Matches the file name, the alternative text and the credit."},
		"library":{"type":"string","maxLength":40,"description":"Handle of a media library, from site.listMediaLibraries."},
		"kind":{"enum":["image","file"],"description":"Images, or everything else."},
		"pageSize":{"type":"integer","minimum":1,"maximum":50,"description":"Default: 30."},
		"after":{"type":"string","maxLength":1024,"description":"The next value of the previous page."}}}`

	getMediaInput = `{"type":"object","additionalProperties":false,"required":["id"],"properties":{
		"id":{"type":"string","minLength":1,"maxLength":64,"description":"File ID."}}}`

	fileProperties = `"id":{"type":"string"},"filename":{"type":"string"},"library":{"type":"string"},
		"mimeType":{"type":"string"},"size":{"type":"integer","description":"Bytes."},"width":{"type":"integer"},"height":{"type":"integer"},
		"alt":{"type":"string","description":"Alternative text offered when the image is placed."},
		"credit":{"type":"string"},"license":{"type":"string"},
		"expiresOn":{"type":"string","description":"YYYY-MM-DD, the day the right to use the file ends."},
		"rights":{"enum":["expiring","expired"],"description":"Present when the right to use the file ends within 30 days, or has ended: do not place an expired file."},
		"createdAt":{"type":"string"},"updatedAt":{"type":"string"}`

	listMediaOutput = `{"type":"object","required":["files"],"properties":{
		"files":{"type":"array","items":{"type":"object","required":["id","filename","library","mimeType"],"properties":{` + fileProperties + `}}},
		"next":{"type":"string","description":"Pass it as after to read the next page."}}}`

	getMediaOutput = `{"type":"object","required":["id","filename","library","mimeType"],"properties":{` + fileProperties + `,
		"data":{"type":"object","description":"Metadata, matching the JSON Schema of the file's library."},
		"duplicates":{"type":"array","items":{"type":"string"},"description":"IDs of files with exactly the same bytes, at most 10."}}}`

	mediaLibrariesOutput = `{"type":"object","required":["libraries"],"properties":{"libraries":{"type":"array","items":{
		"type":"object","required":["handle","name"],"properties":{"handle":{"type":"string"},"name":{"type":"string"},
		"schema":{"type":"object","description":"JSON Schema of the metadata; absent for a library without any."}}}}}}`
)
