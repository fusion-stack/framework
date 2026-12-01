use std::process::ExitCode;

use laravel::prelude::*;

async fn home() -> &'static str {
    "Fusion Stack playground"
}

fn web(route: &mut Router) {
    route.get("/", home);
}

fn main() -> ExitCode {
    Application::configure()
        .with_routing(|routing, _| {
            routing.web(web);
        })
        .run()
}
