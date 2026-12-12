{
  domain.directories = [ "decisions" "documents" "meetings" "domains" ];
  knowledge.directories = map (path: "knowledge/" + path) [ "decisions" "domain" "meetings" "journal" ];
}
