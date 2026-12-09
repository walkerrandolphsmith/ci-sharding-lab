RSpec.describe AddressNormalizer do
  it "abbreviates street types" do
    expect(described_class.call("  12 main street ")).to eq("12 Main St")
  end
end
