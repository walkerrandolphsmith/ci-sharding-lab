RSpec.describe EmailValidator do
  it "accepts a normal address" do
    expect(described_class.valid?("dev@example.com")).to be(true)
  end

  it "rejects an address without a domain" do
    expect(described_class.valid?("dev@")).to be(false)
  end
end
