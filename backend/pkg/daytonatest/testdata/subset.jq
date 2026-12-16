def refs: [.. | objects | .["$ref"]? | select(type == "string" and startswith("#/components/"))] | unique;
def path_of: ltrimstr("#/components/") | split("/");
. as $doc
| ["/api-keys/current","/sandboxes","/sandboxes/search","/sandboxes/{sandbox_id}","/sandboxes/{sandbox_id}/start","/sandboxes/{sandbox_id}/stop","/sandboxes/{sandbox_id}/pause","/sandboxes/{sandbox_id}/resume","/images","/images/search","/images/{id}","/usage/budget","/config","/secrets/{name}","/sandboxes/{sandbox_id}/access-token","/sandboxes/{sandbox_id}/secrets"] as $keep
| ($doc.paths
   | with_entries(select(.key as $k | $keep | index($k)))
   | with_entries(.value |= with_entries(select(.key | IN("get", "post", "put", "delete", "parameters"))))) as $paths
| ({names: ({paths: $paths} | refs), prev: []}
   | until(.names == .prev;
       .prev = .names
       | .names = ((.names + [.names[] | path_of as $p | $doc.components[$p[0]][$p[1]] | refs[]]) | unique))
   | .names) as $names
| {openapi: $doc.openapi, info: $doc.info, paths: $paths,
   components: (reduce $names[] as $r ({}; setpath($r | path_of; $doc.components[($r | path_of)[0]][($r | path_of)[1]])))}
