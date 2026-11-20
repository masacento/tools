// This helps use auto generate libraries you can use in the language of
// your choice. You can have multiple generators if you use multiple languages.
// Just ensure that the output_dir is different for each generator.
// Generator configuration for Go
generator target {
    output_type "go"
    output_dir "../"
    version "0.214.0"
    on_generate "gofmt -w . && goimports -w ."
    client_package_name "github.com/masacento/youtubesum"
}
