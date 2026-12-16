# frontend

One static page (`index.html`, no framework and no build step). Click a product to see its stock,
place an order or receive more stock. Pick Rust, Java or Go at the top; every request and response
is shown on the page.

People never type SKUs, batch references or order IDs: the page derives the SKU from the product
name and generates the other two, as a shop's ordering and purchasing systems would.

`docker compose up --build` serves it at <http://localhost:8080>. nginx (`nginx.conf`) forwards
`/api/rust/*`, `/api/java/*` and `/api/go/*` to the matching backend, so the browser sees one origin
and the backends need no CORS setup. Edit `index.html` and refresh to see changes.
