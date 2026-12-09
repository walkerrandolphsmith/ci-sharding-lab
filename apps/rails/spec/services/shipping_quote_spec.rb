RSpec.describe ShippingQuote do
  it "charges by weight" do
    expect(described_class.cents(weight_grams: 250)).to eq(575)
  end

  it "doubles for express" do
    expect(described_class.cents(weight_grams: 250, express: true)).to eq(1_150)
  end
end
