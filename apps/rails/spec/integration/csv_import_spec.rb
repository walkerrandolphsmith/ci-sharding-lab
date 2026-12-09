RSpec.describe CsvImporter do
  it "parses rows (ARTIFICIALLY SLOW: stands in for importing a large file)" do
    artificial_delay(:csv_import)
    rows = described_class.call("sku,quantity\nmug,3\ncap,1\n")
    expect(rows.map(&:to_h)).to eq([{ sku: "mug", quantity: 3 }, { sku: "cap", quantity: 1 }])
  end

  it "rejects a non-numeric quantity" do
    expect { described_class.call("sku,quantity\nmug,lots\n") }.to raise_error(ArgumentError)
  end
end
