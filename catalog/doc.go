// Package catalog makes the MCP tools of WECP, the WarpEngine Catalog
// Protocol: the read side of the WarpEngine API that stores and the site use.
// They need no token.
//
// [Tools] returns them, every name starting with [Prefix]:
//
//   - catalog_service: GET /api/service with its feeds in one shape whatever
//     the WECP version, by [wecp.NormalizeService]: every feed has capabilities
//     and version (empty and null below api 9).
//   - catalog_search: GET /api/software, one page (page 1 and [DefaultPerPage]
//     titles when the call does not say). By default each title is shortened
//     to a [SummaryEntry]: a model reads twenty of those where it would read
//     two full entries, its named tags included. detail "full" gives the
//     entries as the server sent them.
//   - catalog_software: the full entry of one title by name, found by [Find].
//   - catalog_facets, catalog_vocabulary, catalog_highlighted, catalog_platforms,
//     catalog_builds: the matching endpoints as is.
//   - catalog_download: GET /api/download?path= into a local file, through
//     [engine.Client.Download]. The server counts it as a download.
//
// Every answer is read as WECP api 6: an engine before WarpEngine 6.0 calls the
// asset kind package cartridge and a title's links externalLinks, and
// [wecp.Normalize] renames both, so the model sees one spelling whatever the
// engine. The asset paths, the downloads and the query arguments do not
// change.
//
// Query arguments keep the WECP spelling: snake_case (per_page, owner_id).
// The tags argument of catalog_search and catalog_facets is the exception: an
// object tag → value or a list of "tag:value", which [TagQuery] turns into
// the tag[KEY]=v1,v2 parameters of WECP api 11.
//
// The WECP types and readers come from
// [git.teletypegames.org/libs/ttg-go/wecp] ([wecp.Catalog], [wecp.Entry],
// [wecp.Find]); they type only the fields a summary needs, the WECP page on
// the wiki is the whole contract.
package catalog
