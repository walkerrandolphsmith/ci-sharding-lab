RSpec.describe "GET /health" do
  it "reports ok" do
    get "/health"
    expect(response).to have_http_status(:ok)
    expect(response.parsed_body).to eq("status" => "ok")
  end
end
